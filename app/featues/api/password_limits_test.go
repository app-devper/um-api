package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"um/app/core/constant"
	"um/app/core/errs"
	"um/app/core/utils"
	"um/app/domain/model"
	"um/app/domain/repository"
	"um/app/domain/session"
	"um/app/domain/useradmin"
	"um/db"
	"um/middlewares"

	"github.com/alicebob/miniredis/v2"
	"github.com/gin-gonic/gin"
	"github.com/go-redis/redis/v8"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// passwordLimit is how many password checks one User gets per minute on a
// route that compares a password for a signed-in User.
const passwordLimit = 5

// signedInRouter serves the User and Passkey routes on a group that takes the
// signed-in User from the X-Test-User header, standing in for RequireSession.
func signedInRouter(t *testing.T, users *countingUsers) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	r := gin.New()
	public := r.Group("/api/um/v1")
	signedIn := public.Group("", func(ctx *gin.Context) { ctx.Set(middlewares.UserId, ctx.GetHeader("X-Test-User")) })
	lockoutOff := repository.NewLoginGuardEntity(&db.Resource{RdDB: rdb}, false)
	sessions := session.NewManager("test-secret", nil, users, session.WithLogin(nil, lockoutOff))
	ApplyAuthAPI(public, signedIn, sessions, nil, nil, nil, nil, nil, rdb)
	ApplyUserAPI(signedIn, nil, useradmin.New(users, nil, nil, nil), rdb)
	ApplyPasskeyAPI(public, signedIn, nil, rdb)
	return r
}

func twoUsers(t *testing.T) (users *countingUsers, alice, bob string) {
	t.Helper()
	hashed, err := utils.HashPassword("right-password")
	if err != nil {
		t.Fatal(err)
	}
	users = &countingUsers{byId: map[string]*model.User{}, lookups: map[string]int{}}
	ids := []string{}
	for _, name := range []string{"alice", "bob"} {
		u := &model.User{Id: primitive.NewObjectID(), Username: name, Password: hashed, ClientId: "123", Role: constant.USER, Status: constant.ACTIVE}
		users.byId[u.Id.Hex()] = u
		ids = append(ids, u.Id.Hex())
	}
	return users, ids[0], ids[1]
}

func send(r *gin.Engine, method, path, userId, body string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Test-User", userId)
	r.ServeHTTP(w, req)
	return w
}

const wrongChange = `{"oldPassword":"wrong","newPassword":"new-password-1"}`

func TestChangePasswordIsRateLimitedPerUser(t *testing.T) {
	users, alice, _ := twoUsers(t)
	r := signedInRouter(t, users)

	for i := 1; i <= passwordLimit; i++ {
		if w := send(r, http.MethodPut, "/api/um/v1/user/change-password", alice, wrongChange); w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), errs.ErrWrongPassword) {
			t.Fatalf("attempt %d: expected 400 %s, got %d %s", i, errs.ErrWrongPassword, w.Code, w.Body.String())
		}
	}
	w := send(r, http.MethodPut, "/api/um/v1/user/change-password", alice, wrongChange)

	if w.Code != http.StatusTooManyRequests || !strings.Contains(w.Body.String(), errs.ErrRateLimited) {
		t.Fatalf("attempt %d: expected 429 %s, got %d %s", passwordLimit+1, errs.ErrRateLimited, w.Code, w.Body.String())
	}
	if users.lookups[alice] != passwordLimit {
		t.Fatalf("the refused attempt still reached the password check: %d lookups, want %d", users.lookups[alice], passwordLimit)
	}
}

func TestChangePasswordLimitOfOneUserDoesNotRefuseAnother(t *testing.T) {
	users, alice, bob := twoUsers(t)
	r := signedInRouter(t, users)
	for i := 0; i <= passwordLimit; i++ {
		send(r, http.MethodPut, "/api/um/v1/user/change-password", alice, wrongChange)
	}

	w := send(r, http.MethodPut, "/api/um/v1/user/change-password", bob, wrongChange)

	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), errs.ErrWrongPassword) {
		t.Fatalf("bob shares alice's address but not her limit: expected 400 %s, got %d %s", errs.ErrWrongPassword, w.Code, w.Body.String())
	}
}

// The body is empty so the handler refuses it before it needs the Passkey
// service; only the limiter's verdict differs between Users.
func TestPasskeyOptionsLimitOfOneUserDoesNotRefuseAnother(t *testing.T) {
	users, alice, bob := twoUsers(t)
	r := signedInRouter(t, users)
	for i := 0; i <= passwordLimit; i++ {
		send(r, http.MethodPost, "/api/um/v1/auth/passkeys/options", alice, `{}`)
	}
	if w := send(r, http.MethodPost, "/api/um/v1/auth/passkeys/options", alice, `{}`); w.Code != http.StatusTooManyRequests {
		t.Fatalf("alice past her limit: expected 429, got %d %s", w.Code, w.Body.String())
	}

	w := send(r, http.MethodPost, "/api/um/v1/auth/passkeys/options", bob, `{}`)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("bob shares alice's address but not her limit: expected 400, got %d %s", w.Code, w.Body.String())
	}
}

// verify-password, change-password and passkey options all compare the
// current password, so they share one budget: spreading guesses across them
// must not multiply it.
func TestPasswordChecksShareOneBudgetPerUser(t *testing.T) {
	users, alice, _ := twoUsers(t)
	r := signedInRouter(t, users)
	send(r, http.MethodPost, "/api/um/v1/auth/verify-password", alice, `{"password":"wrong","objective":"x"}`)
	send(r, http.MethodPost, "/api/um/v1/auth/verify-password", alice, `{"password":"wrong","objective":"x"}`)
	send(r, http.MethodPut, "/api/um/v1/user/change-password", alice, wrongChange)
	send(r, http.MethodPut, "/api/um/v1/user/change-password", alice, wrongChange)
	send(r, http.MethodPost, "/api/um/v1/auth/passkeys/options", alice, `{}`)

	w := send(r, http.MethodPut, "/api/um/v1/user/change-password", alice, wrongChange)

	if w.Code != http.StatusTooManyRequests || !strings.Contains(w.Body.String(), errs.ErrRateLimited) {
		t.Fatalf("sixth password check in a minute across routes: expected 429 %s, got %d %s", errs.ErrRateLimited, w.Code, w.Body.String())
	}
}
