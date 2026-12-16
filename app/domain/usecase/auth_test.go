package usecase

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"um/app/core/config"
	"um/app/core/constant"
	"um/app/core/errs"
	"um/app/core/utils"
	"um/app/domain/model"
	"um/app/domain/repository"
	"um/app/domain/session"
	"um/app/featues/request"
	"um/middlewares"

	"github.com/gin-gonic/gin"
	"github.com/go-redis/redis/v8"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

type authTestUserRepo struct {
	user *model.User
}

func (r *authTestUserRepo) CreateIndex() (string, error) { return "", nil }
func (r *authTestUserRepo) GetUsers() ([]model.User, error) {
	panic("unexpected call")
}
func (r *authTestUserRepo) GetUserAll(clientId string) ([]model.User, error) {
	panic("unexpected call")
}
func (r *authTestUserRepo) GetUserByUsername(username string) (*model.User, error) {
	if r.user == nil || r.user.Username != utils.NormalizeUsername(username) {
		return nil, mongo.ErrNoDocuments
	}
	return r.user, nil
}
func (r *authTestUserRepo) GetUserById(id string) (*model.User, error) {
	if r.user == nil || r.user.Id.Hex() != id {
		return nil, mongo.ErrNoDocuments
	}
	return r.user, nil
}
func (r *authTestUserRepo) GetUserByClientId(id string, clientId string) (*model.User, error) {
	panic("unexpected call")
}
func (r *authTestUserRepo) CreateUser(form request.User, role string) (*model.User, error) {
	panic("unexpected call")
}
func (r *authTestUserRepo) RemoveUserById(id string, clientId string) (*model.User, error) {
	panic("unexpected call")
}
func (r *authTestUserRepo) UpdateUserById(id string, clientId string, form request.UpdateUser) (*model.User, error) {
	panic("unexpected call")
}
func (r *authTestUserRepo) UpdateStatusById(id string, clientId string, form request.UpdateStatus) (*model.User, error) {
	panic("unexpected call")
}
func (r *authTestUserRepo) UpdateRoleById(id string, clientId string, form request.UpdateRole) (*model.User, error) {
	panic("unexpected call")
}
func (r *authTestUserRepo) ChangePassword(id string, clientId string, form request.ChangePassword) (*model.User, error) {
	panic("unexpected call")
}
func (r *authTestUserRepo) SetPassword(id string, clientId string, form request.SetPassword) (*model.User, error) {
	panic("unexpected call")
}

type authTestSessionRepo struct {
	created        bool
	system         string
	removed        []string
	getByID        map[string]string
	listItems      []repository.SessionInfo
	listUserID     string
	listCurrentID  string
	revokeUserID   string
	revokeCurrent  string
	revokeCount    int
	updatedSession string
	updatedTTL     time.Duration
	getErr         error
	removeErr      error
	listErr        error
	revokeOtherErr error
	updateErr      error
}

func (r *authTestSessionRepo) CreateSession(userId string, expiration time.Duration, metadata repository.SessionMetadata) (string, error) {
	r.created = true
	r.system = metadata.System
	return "session-123", nil
}
func (r *authTestSessionRepo) UpdateSessionExpireById(sessionId string, expiration time.Duration) error {
	r.updatedSession = sessionId
	r.updatedTTL = expiration
	if r.updateErr != nil {
		return r.updateErr
	}
	return nil
}
func (r *authTestSessionRepo) RemoveSessionById(sessionId string) error {
	if r.removeErr != nil {
		return r.removeErr
	}
	r.removed = append(r.removed, sessionId)
	return nil
}
func (r *authTestSessionRepo) GetSessionById(sessionId string) (*repository.SessionData, error) {
	if r.getErr != nil {
		return nil, r.getErr
	}
	userID, ok := r.getByID[sessionId]
	if !ok {
		return nil, redis.Nil
	}
	return &repository.SessionData{UserId: userID, System: r.system}, nil
}
func (r *authTestSessionRepo) ListUserSessions(userId string, currentSessionId string) ([]repository.SessionInfo, error) {
	r.listUserID = userId
	r.listCurrentID = currentSessionId
	if r.listErr != nil {
		return nil, r.listErr
	}
	return r.listItems, nil
}
func (r *authTestSessionRepo) RevokeOtherSessions(userId string, currentSessionId string) (int, error) {
	r.revokeUserID = userId
	r.revokeCurrent = currentSessionId
	if r.revokeOtherErr != nil {
		return 0, r.revokeOtherErr
	}
	return r.revokeCount, nil
}

type authTestSystemRepo struct {
	system           *model.System
	byClient         map[string][]model.System
	byCode           map[string][]model.System
	systemsResult    []model.System
	systemsErr       error
	createdSystem    *model.System
	createErr        error
	removedSystemId  string
	removeSystemRes  *model.System
	removeErr        error
	updatedSystemId  string
	updateSystemRes  *model.System
	updateSystemErr  error
	getByIdId        string
	getByIdResult    *model.System
	getByIdErr       error
	getSystemsFilter request.GetSystems
	getSystemsCalled bool
	err              error
}

func (r *authTestSystemRepo) GetSystems(form request.GetSystems) ([]model.System, error) {
	r.getSystemsCalled = true
	r.getSystemsFilter = form
	if r.systemsErr != nil {
		return nil, r.systemsErr
	}
	return r.systemsResult, nil
}
func (r *authTestSystemRepo) GetSystemsByClientId(clientId string) ([]model.System, error) {
	if r.byClient != nil {
		return r.byClient[clientId], nil
	}
	if r.system != nil && r.system.ClientId == clientId {
		return []model.System{*r.system}, nil
	}
	return nil, nil
}
func (r *authTestSystemRepo) GetSystemsByCode(systemCode string) ([]model.System, error) {
	return r.byCode[systemCode], nil
}
func (r *authTestSystemRepo) GetSystemById(id string) (*model.System, error) {
	r.getByIdId = id
	if r.getByIdErr != nil {
		return nil, r.getByIdErr
	}
	return r.getByIdResult, nil
}
func (r *authTestSystemRepo) GetSystem(clientId string, systemCode string) (*model.System, error) {
	if r.err != nil {
		return nil, r.err
	}
	if r.system != nil && r.system.ClientId == clientId && r.system.SystemCode == systemCode {
		return r.system, nil
	}
	for _, s := range r.byClient[clientId] {
		if s.SystemCode == systemCode {
			return &s, nil
		}
	}
	return nil, mongo.ErrNoDocuments
}
func (r *authTestSystemRepo) CreateSystem(form request.System, systemName string) (*model.System, error) {
	if r.createErr != nil {
		return nil, r.createErr
	}
	created := &model.System{
		Id:         primitive.NewObjectID(),
		ClientId:   form.ClientId,
		SystemName: systemName,
		SystemCode: form.SystemCode,
		Host:       form.Host,
	}
	r.createdSystem = created
	return created, nil
}
func (r *authTestSystemRepo) RemoveSystemById(id string) (*model.System, error) {
	r.removedSystemId = id
	if r.removeErr != nil {
		return nil, r.removeErr
	}
	return r.removeSystemRes, nil
}
func (r *authTestSystemRepo) UpdateSystemById(id string, form request.UpdateSystem) (*model.System, error) {
	r.updatedSystemId = id
	if r.updateSystemErr != nil {
		return nil, r.updateSystemErr
	}
	return r.updateSystemRes, nil
}

type authTestLoginGuard struct {
	locked   bool
	recorded []string
	reset    []string
}

func (g *authTestLoginGuard) IsLocked(username string) (bool, error) { return g.locked, nil }
func (g *authTestLoginGuard) RecordFailure(username string) error {
	g.recorded = append(g.recorded, username)
	return nil
}
func (g *authTestLoginGuard) Reset(username string) error {
	g.reset = append(g.reset, username)
	return nil
}
func (g *authTestLoginGuard) Unlock(username string) error { panic("unexpected call") }

type authTestSSOTicketRepo struct {
	payload     *repository.TicketPayload
	err         error
	createInput *repository.TicketPayload
	createRes   string
	createErr   error
}

func (r *authTestSSOTicketRepo) Create(payload repository.TicketPayload) (string, error) {
	r.createInput = &payload
	if r.createErr != nil {
		return "", r.createErr
	}
	if r.createRes == "" {
		return "ticket-created", nil
	}
	return r.createRes, nil
}

func (r *authTestSSOTicketRepo) Consume(ticket string) (*repository.TicketPayload, error) {
	if r.err != nil {
		return nil, r.err
	}
	if r.payload == nil {
		return nil, repository.ErrTicketNotFound
	}
	return r.payload, nil
}

func TestLoginRejectsUnknownSystemForUserTenant(t *testing.T) {
	gin.SetMode(gin.TestMode)

	hashed, err := utils.HashPassword("password123")
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}

	userRepo := &authTestUserRepo{
		user: &model.User{
			Id:       primitive.NewObjectID(),
			Username: "alice",
			Password: hashed,
			ClientId: "123",
			Role:     constant.ADMIN,
			Status:   constant.ACTIVE,
		},
	}
	sessionRepo := &authTestSessionRepo{}
	systemRepo := &authTestSystemRepo{}
	loginGuard := &authTestLoginGuard{}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	body, _ := json.Marshal(gin.H{
		"username": " alice ",
		"password": "password123",
		"system":   "UM",
	})
	c.Request = httptest.NewRequest(http.MethodPost, "/auth/login", bytes.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")

	Login(session.NewManager("test-secret", sessionRepo, userRepo, session.WithLogin(systemRepo, loginGuard)))(c)

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d body=%s", w.Code, w.Body.String())
	}
	if sessionRepo.created {
		t.Fatal("expected no session to be created when system is invalid")
	}
	if len(loginGuard.recorded) != 1 || loginGuard.recorded[0] != "alice" {
		t.Fatalf("expected normalized username to be recorded as failure, got %#v", loginGuard.recorded)
	}
}

func TestLoginCreatesSessionWhenSystemBelongsToUserTenant(t *testing.T) {
	gin.SetMode(gin.TestMode)

	hashed, err := utils.HashPassword("password123")
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}

	userRepo := &authTestUserRepo{
		user: &model.User{
			Id:       primitive.NewObjectID(),
			Username: "alice",
			Password: hashed,
			ClientId: "123",
			Role:     constant.ADMIN,
			Status:   constant.ACTIVE,
		},
	}
	sessionRepo := &authTestSessionRepo{}
	systemRepo := &authTestSystemRepo{
		system: &model.System{
			Id:         primitive.NewObjectID(),
			ClientId:   "123",
			SystemCode: "UM",
		},
	}
	loginGuard := &authTestLoginGuard{}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	body, _ := json.Marshal(gin.H{
		"username": " alice ",
		"password": "password123",
		"system":   "UM",
	})
	c.Request = httptest.NewRequest(http.MethodPost, "/auth/login", bytes.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")

	Login(session.NewManager("test-secret", sessionRepo, userRepo, session.WithLogin(systemRepo, loginGuard)))(c)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", w.Code, w.Body.String())
	}
	if !sessionRepo.created {
		t.Fatal("expected session to be created")
	}
	if sessionRepo.system != "UM" {
		t.Fatalf("expected session system UM, got %q", sessionRepo.system)
	}
	if len(loginGuard.recorded) != 0 {
		t.Fatalf("expected no recorded failures, got %#v", loginGuard.recorded)
	}
	if len(loginGuard.reset) != 1 || loginGuard.reset[0] != "alice" {
		t.Fatalf("expected normalized username reset, got %#v", loginGuard.reset)
	}
	var resp struct {
		AccessToken string `json:"accessToken"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if resp.AccessToken == "" {
		t.Fatal("expected access token in response")
	}
}

func TestLoginRejectsWrongPassword(t *testing.T) {
	gin.SetMode(gin.TestMode)

	hashed, err := utils.HashPassword("password123")
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}

	userRepo := &authTestUserRepo{
		user: &model.User{
			Id:       primitive.NewObjectID(),
			Username: "alice",
			Password: hashed,
			ClientId: "123",
			Role:     constant.ADMIN,
			Status:   constant.ACTIVE,
		},
	}
	sessionRepo := &authTestSessionRepo{}
	systemRepo := &authTestSystemRepo{
		system: &model.System{
			Id:         primitive.NewObjectID(),
			ClientId:   "123",
			SystemCode: "UM",
		},
	}
	loginGuard := &authTestLoginGuard{}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	body, _ := json.Marshal(gin.H{
		"username": " alice ",
		"password": "wrong-password",
		"system":   "UM",
	})
	c.Request = httptest.NewRequest(http.MethodPost, "/auth/login", bytes.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")

	Login(session.NewManager("test-secret", sessionRepo, userRepo, session.WithLogin(systemRepo, loginGuard)))(c)

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d body=%s", w.Code, w.Body.String())
	}
	if sessionRepo.created {
		t.Fatal("expected no session to be created")
	}
	if len(loginGuard.recorded) != 1 || loginGuard.recorded[0] != "alice" {
		t.Fatalf("expected normalized username to be recorded as failure, got %#v", loginGuard.recorded)
	}
	if len(loginGuard.reset) != 0 {
		t.Fatalf("expected no reset on wrong password, got %#v", loginGuard.reset)
	}
}

func TestLoginRejectsInactiveUser(t *testing.T) {
	gin.SetMode(gin.TestMode)

	hashed, err := utils.HashPassword("password123")
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}

	userRepo := &authTestUserRepo{
		user: &model.User{
			Id:       primitive.NewObjectID(),
			Username: "alice",
			Password: hashed,
			ClientId: "123",
			Role:     constant.ADMIN,
			Status:   constant.INACTIVE,
		},
	}
	sessionRepo := &authTestSessionRepo{}
	systemRepo := &authTestSystemRepo{
		system: &model.System{
			Id:         primitive.NewObjectID(),
			ClientId:   "123",
			SystemCode: "UM",
		},
	}
	loginGuard := &authTestLoginGuard{}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	body, _ := json.Marshal(gin.H{
		"username": " alice ",
		"password": "password123",
		"system":   "UM",
	})
	c.Request = httptest.NewRequest(http.MethodPost, "/auth/login", bytes.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")

	Login(session.NewManager("test-secret", sessionRepo, userRepo, session.WithLogin(systemRepo, loginGuard)))(c)

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d body=%s", w.Code, w.Body.String())
	}
	if sessionRepo.created {
		t.Fatal("expected no session to be created")
	}
	if len(loginGuard.recorded) != 1 || loginGuard.recorded[0] != "alice" {
		t.Fatalf("expected normalized username to be recorded for inactive user, got %#v", loginGuard.recorded)
	}
	if len(loginGuard.reset) != 0 {
		t.Fatalf("expected no reset for inactive user, got %#v", loginGuard.reset)
	}
}

func TestLoginRemovesSessionWhenTokenGenerationFails(t *testing.T) {
	gin.SetMode(gin.TestMode)

	hashed, err := utils.HashPassword("password123")
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}

	userRepo := &authTestUserRepo{
		user: &model.User{
			Id:       primitive.NewObjectID(),
			Username: "alice",
			Password: hashed,
			ClientId: "123",
			Role:     constant.ADMIN,
			Status:   constant.ACTIVE,
		},
	}
	sessionRepo := &authTestSessionRepo{}
	systemRepo := &authTestSystemRepo{
		system: &model.System{
			Id:         primitive.NewObjectID(),
			ClientId:   "123",
			SystemCode: "UM",
		},
	}
	loginGuard := &authTestLoginGuard{}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	body, _ := json.Marshal(gin.H{
		"username": "alice",
		"password": "password123",
		"system":   "UM",
	})
	c.Request = httptest.NewRequest(http.MethodPost, "/auth/login", bytes.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")

	Login(session.NewManager("", sessionRepo, userRepo, session.WithLogin(systemRepo, loginGuard)))(c)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d body=%s", w.Code, w.Body.String())
	}
	if !sessionRepo.created {
		t.Fatal("expected session to be created before token generation")
	}
	if len(sessionRepo.removed) != 1 || sessionRepo.removed[0] != "session-123" {
		t.Fatalf("expected leaked session to be removed, got %#v", sessionRepo.removed)
	}
}

func TestExchangeSSOTicketRemovesSessionWhenTokenGenerationFails(t *testing.T) {
	gin.SetMode(gin.TestMode)

	userID := primitive.NewObjectID()
	userRepo := &authTestUserRepo{
		user: &model.User{
			Id:       userID,
			Username: "alice",
			ClientId: "123",
			Role:     constant.ADMIN,
			Status:   constant.ACTIVE,
		},
	}
	sessionRepo := &authTestSessionRepo{}
	ssoRepo := &authTestSSOTicketRepo{
		payload: &repository.TicketPayload{
			UserId:   userID.Hex(),
			Role:     constant.ADMIN,
			ClientId: "123",
			System:   "UM",
		},
	}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	body, _ := json.Marshal(gin.H{
		"ticket": "ticket-123",
	})
	c.Request = httptest.NewRequest(http.MethodPost, "/auth/exchange", bytes.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")

	ExchangeSSOTicket(ssoManager("", sessionRepo, userRepo), ssoRepo)(c)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d body=%s", w.Code, w.Body.String())
	}
	if !sessionRepo.created {
		t.Fatal("expected session to be created before token generation")
	}
	if len(sessionRepo.removed) != 1 || sessionRepo.removed[0] != "session-123" {
		t.Fatalf("expected leaked session to be removed, got %#v", sessionRepo.removed)
	}
}

func requireSessionRequest(t *testing.T, sessions *session.Manager, authorization string) (*gin.Context, *httptest.ResponseRecorder) {
	t.Helper()
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/user/info", nil)
	if authorization != "" {
		c.Request.Header.Set("Authorization", authorization)
	}
	RequireSession(sessions)(c)
	return c, w
}

func issueTestToken(t *testing.T, sessions *session.Manager, user *model.User) string {
	t.Helper()
	token, err := sessions.Issue(user, "UM", session.Metadata{})
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	return token
}

func TestRequireSessionSetsPrincipalFromLiveUser(t *testing.T) {
	gin.SetMode(gin.TestMode)

	userID := primitive.NewObjectID()
	user := &model.User{Id: userID, Username: "alice", ClientId: "123", Role: constant.MANAGER, Status: constant.ACTIVE}
	sessionRepo := &authTestSessionRepo{getByID: map[string]string{"session-123": userID.Hex()}}
	userRepo := &authTestUserRepo{user: user}
	sessions := session.NewManager("test-secret", sessionRepo, userRepo)
	token := issueTestToken(t, sessions, user)
	user.Role = constant.ADMIN

	c, w := requireSessionRequest(t, sessions, "Bearer "+token)

	if c.IsAborted() {
		t.Fatalf("expected middleware to continue, got %d body=%s", w.Code, w.Body.String())
	}
	if got := c.GetString(middlewares.UserId); got != userID.Hex() {
		t.Fatalf("expected user id to be set, got %q", got)
	}
	if got := c.GetString(middlewares.SessionId); got != "session-123" {
		t.Fatalf("expected session id to be set, got %q", got)
	}
	if got := c.GetString(middlewares.Role); got != constant.ADMIN {
		t.Fatalf("expected live role, got %q", got)
	}
	if got := c.GetString(middlewares.ClientId); got != "123" {
		t.Fatalf("expected clientId 123, got %q", got)
	}
	if got := c.GetString(middlewares.System); got != "UM" {
		t.Fatalf("expected system UM, got %q", got)
	}
	if _, ok := c.Value(middlewares.Principal).(*session.Principal); !ok {
		t.Fatal("expected principal in context")
	}
}

func TestRequireSessionRejectsMissingHeader(t *testing.T) {
	gin.SetMode(gin.TestMode)
	sessions := session.NewManager("test-secret", &authTestSessionRepo{}, &authTestUserRepo{})

	for _, header := range []string{"", "Token abc", "Bearer "} {
		_, w := requireSessionRequest(t, sessions, header)
		if w.Code != http.StatusUnauthorized || !bytes.Contains(w.Body.Bytes(), []byte(errs.ErrMissingAuthHeader)) {
			t.Fatalf("header %q: expected 401 %s, got %d body=%s", header, errs.ErrMissingAuthHeader, w.Code, w.Body.String())
		}
	}
}

func TestRequireSessionRejectsRevokedSession(t *testing.T) {
	gin.SetMode(gin.TestMode)

	user := &model.User{Id: primitive.NewObjectID(), ClientId: "123", Role: constant.ADMIN, Status: constant.ACTIVE}
	sessionRepo := &authTestSessionRepo{}
	sessions := session.NewManager("test-secret", sessionRepo, &authTestUserRepo{user: user})
	token := issueTestToken(t, sessions, user)

	c, w := requireSessionRequest(t, sessions, "Bearer "+token)

	if w.Code != http.StatusUnauthorized || !bytes.Contains(w.Body.Bytes(), []byte(errs.ErrSessionInvalid)) {
		t.Fatalf("expected 401 %s, got %d body=%s", errs.ErrSessionInvalid, w.Code, w.Body.String())
	}
	if got := c.GetString(middlewares.UserId); got != "" {
		t.Fatalf("expected no user id to be set, got %q", got)
	}
}

func TestRequireSessionRejectsInactiveUser(t *testing.T) {
	gin.SetMode(gin.TestMode)

	userID := primitive.NewObjectID()
	user := &model.User{Id: userID, ClientId: "123", Role: constant.ADMIN, Status: constant.ACTIVE}
	sessionRepo := &authTestSessionRepo{getByID: map[string]string{"session-123": userID.Hex()}}
	sessions := session.NewManager("test-secret", sessionRepo, &authTestUserRepo{user: user})
	token := issueTestToken(t, sessions, user)
	user.Status = constant.INACTIVE

	c, w := requireSessionRequest(t, sessions, "Bearer "+token)

	if w.Code != http.StatusUnauthorized || !bytes.Contains(w.Body.Bytes(), []byte(errs.ErrTokenInvalid)) {
		t.Fatalf("expected 401 %s, got %d body=%s", errs.ErrTokenInvalid, w.Code, w.Body.String())
	}
	if !c.IsAborted() {
		t.Fatal("expected middleware to abort on inactive user")
	}
}

func TestListSessionsReturnsItems(t *testing.T) {
	gin.SetMode(gin.TestMode)

	sessionRepo := &authTestSessionRepo{
		listItems: []repository.SessionInfo{
			{SessionId: "s1", Current: true},
			{SessionId: "s2", Current: false},
		},
	}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Set(middlewares.UserId, "user-123")
	c.Set(middlewares.SessionId, "s1")

	ListSessions(session.NewManager("", sessionRepo, nil))(c)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", w.Code, w.Body.String())
	}
	if sessionRepo.listUserID != "user-123" || sessionRepo.listCurrentID != "s1" {
		t.Fatalf("expected list inputs to be forwarded, got user=%q current=%q", sessionRepo.listUserID, sessionRepo.listCurrentID)
	}
	var items []repository.SessionInfo
	if err := json.Unmarshal(w.Body.Bytes(), &items); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("expected 2 sessions, got %d", len(items))
	}
}

func TestRevokeSessionRejectsCurrentSession(t *testing.T) {
	gin.SetMode(gin.TestMode)

	sessionRepo := &authTestSessionRepo{}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Params = gin.Params{{Key: "id", Value: "current-session"}}
	c.Set(middlewares.UserId, "user-123")
	c.Set(middlewares.SessionId, "current-session")

	RevokeSession(session.NewManager("", sessionRepo, nil))(c)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d body=%s", w.Code, w.Body.String())
	}
	if len(sessionRepo.removed) != 0 {
		t.Fatalf("expected no session removal, got %#v", sessionRepo.removed)
	}
}

func TestRevokeSessionRejectsOtherUsersSession(t *testing.T) {
	gin.SetMode(gin.TestMode)

	sessionRepo := &authTestSessionRepo{
		getByID: map[string]string{
			"target-session": "other-user",
		},
	}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Params = gin.Params{{Key: "id", Value: "target-session"}}
	c.Set(middlewares.UserId, "user-123")
	c.Set(middlewares.SessionId, "current-session")

	RevokeSession(session.NewManager("", sessionRepo, nil))(c)

	if w.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d body=%s", w.Code, w.Body.String())
	}
	if len(sessionRepo.removed) != 0 {
		t.Fatalf("expected no session removal, got %#v", sessionRepo.removed)
	}
}

func TestRevokeSessionRemovesOwnedSession(t *testing.T) {
	gin.SetMode(gin.TestMode)

	sessionRepo := &authTestSessionRepo{
		getByID: map[string]string{
			"target-session": "user-123",
		},
	}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Params = gin.Params{{Key: "id", Value: "target-session"}}
	c.Set(middlewares.UserId, "user-123")
	c.Set(middlewares.SessionId, "current-session")

	RevokeSession(session.NewManager("", sessionRepo, nil))(c)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", w.Code, w.Body.String())
	}
	if len(sessionRepo.removed) != 1 || sessionRepo.removed[0] != "target-session" {
		t.Fatalf("expected target session to be removed, got %#v", sessionRepo.removed)
	}
}

func TestRevokeOtherSessionsReturnsCount(t *testing.T) {
	gin.SetMode(gin.TestMode)

	sessionRepo := &authTestSessionRepo{revokeCount: 3}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Set(middlewares.UserId, "user-123")
	c.Set(middlewares.SessionId, "current-session")

	RevokeOtherSessions(session.NewManager("", sessionRepo, nil))(c)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", w.Code, w.Body.String())
	}
	if sessionRepo.revokeUserID != "user-123" || sessionRepo.revokeCurrent != "current-session" {
		t.Fatalf("expected revoke inputs to be forwarded, got user=%q current=%q", sessionRepo.revokeUserID, sessionRepo.revokeCurrent)
	}
	var resp struct {
		Message string `json:"message"`
		Revoked int    `json:"revoked"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if resp.Revoked != 3 {
		t.Fatalf("expected revoked count 3, got %d", resp.Revoked)
	}
}

func TestKeepAliveReturnsTokenAndExtendsSession(t *testing.T) {
	gin.SetMode(gin.TestMode)

	userID := primitive.NewObjectID()
	userRepo := &authTestUserRepo{
		user: &model.User{
			Id:       userID,
			Username: "alice",
			ClientId: "123",
			Role:     constant.ADMIN,
			Status:   constant.ACTIVE,
		},
	}
	sessionRepo := &authTestSessionRepo{}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Set(middlewares.Principal, &session.Principal{
		SessionId: "session-123",
		UserId:    userID.Hex(),
		Role:      constant.ADMIN,
		System:    "UM",
		ClientId:  "123",
	})

	KeepAlive(session.NewManager("test-secret", sessionRepo, userRepo))(c)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", w.Code, w.Body.String())
	}
	if sessionRepo.updatedSession != "session-123" {
		t.Fatalf("expected keep-alive to refresh session-123, got %q", sessionRepo.updatedSession)
	}
	if sessionRepo.updatedTTL != config.AccessTokenTime {
		t.Fatalf("expected keep-alive ttl %v, got %v", config.AccessTokenTime, sessionRepo.updatedTTL)
	}
	var resp struct {
		AccessToken string `json:"accessToken"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if resp.AccessToken == "" {
		t.Fatal("expected access token")
	}
}

func TestKeepAliveRemovesSessionWhenTokenGenerationFails(t *testing.T) {
	gin.SetMode(gin.TestMode)

	userID := primitive.NewObjectID()
	userRepo := &authTestUserRepo{
		user: &model.User{
			Id:       userID,
			Username: "alice",
			ClientId: "123",
			Role:     constant.ADMIN,
			Status:   constant.ACTIVE,
		},
	}
	sessionRepo := &authTestSessionRepo{}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Set(middlewares.Principal, &session.Principal{
		SessionId: "session-123",
		UserId:    userID.Hex(),
		Role:      constant.ADMIN,
		System:    "UM",
		ClientId:  "123",
	})

	KeepAlive(session.NewManager("", sessionRepo, userRepo))(c)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d body=%s", w.Code, w.Body.String())
	}
	if len(sessionRepo.removed) != 1 || sessionRepo.removed[0] != "session-123" {
		t.Fatalf("expected current session to be removed on signing failure, got %#v", sessionRepo.removed)
	}
}

func TestLogoutRemovesSession(t *testing.T) {
	gin.SetMode(gin.TestMode)

	sessionRepo := &authTestSessionRepo{}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Set(middlewares.SessionId, "session-123")

	Logout(session.NewManager("", sessionRepo, nil))(c)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", w.Code, w.Body.String())
	}
	if len(sessionRepo.removed) != 1 || sessionRepo.removed[0] != "session-123" {
		t.Fatalf("expected session to be removed, got %#v", sessionRepo.removed)
	}
}

// verifyPassword posts a password to POST /auth/verify-password as the
// signed-in user "alice" (stored under the given username) and returns the
// response with the lockout guard the handler used.
func verifyPassword(t *testing.T, storedUsername, password string, guard *authTestLoginGuard) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	hashed, err := utils.HashPassword("password123")
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	userID := primitive.NewObjectID()
	userRepo := &authTestUserRepo{
		user: &model.User{
			Id:       userID,
			Username: storedUsername,
			Password: hashed,
			ClientId: "123",
			Role:     constant.ADMIN,
			Status:   constant.ACTIVE,
		},
	}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	body, _ := json.Marshal(gin.H{
		"password":  password,
		"objective": "sensitive-action",
	})
	c.Request = httptest.NewRequest(http.MethodPost, "/auth/verify-password", bytes.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set(middlewares.UserId, userID.Hex())

	VerifyPassword(session.NewManager("test-secret", &authTestSessionRepo{}, userRepo, session.WithLogin(&authTestSystemRepo{}, guard)))(c)

	return w
}

func TestVerifyPasswordRejectsWrongPassword(t *testing.T) {
	w := verifyPassword(t, "alice", "wrong-password", &authTestLoginGuard{})

	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), errs.ErrWrongPassword) {
		t.Fatalf("expected 400 %s, got %d body=%s", errs.ErrWrongPassword, w.Code, w.Body.String())
	}
}

func TestVerifyPasswordReturnsSuccessForCorrectPassword(t *testing.T) {
	guard := &authTestLoginGuard{}

	w := verifyPassword(t, "alice", "password123", guard)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", w.Code, w.Body.String())
	}
	var resp struct {
		Message string `json:"message"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if resp.Message != "success" {
		t.Fatalf("expected success message, got %q", resp.Message)
	}
	if len(guard.reset) != 1 || len(guard.recorded) != 0 {
		t.Fatalf("a right password resets the lockout once and records nothing, got reset %#v recorded %#v", guard.reset, guard.recorded)
	}
}

func TestVerifyPasswordRecordsAFailureUnderTheNormalizedUsername(t *testing.T) {
	guard := &authTestLoginGuard{}

	w := verifyPassword(t, "Alice ", "wrong-password", guard)

	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), errs.ErrWrongPassword) {
		t.Fatalf("expected 400 %s, got %d %s", errs.ErrWrongPassword, w.Code, w.Body.String())
	}
	// The key is utils.NormalizeUsername of the stored username (trimmed, case
	// kept), the same key a failed login records under.
	if len(guard.recorded) != 1 || guard.recorded[0] != "Alice" {
		t.Fatalf("expected one failure under 'Alice', got %#v", guard.recorded)
	}
}

func TestVerifyPasswordRefusesALockedUserWith429(t *testing.T) {
	guard := &authTestLoginGuard{locked: true}

	w := verifyPassword(t, "alice", "password123", guard)

	if w.Code != http.StatusTooManyRequests || !strings.Contains(w.Body.String(), errs.ErrRateLimited) {
		t.Fatalf("expected 429 %s, got %d %s", errs.ErrRateLimited, w.Code, w.Body.String())
	}
	if len(guard.recorded) != 0 {
		t.Fatalf("a locked user's attempt must not be counted again, got %#v", guard.recorded)
	}
}

func TestVerifySessionReportsLivePrincipalThroughRoute(t *testing.T) {
	gin.SetMode(gin.TestMode)

	userID := primitive.NewObjectID()
	user := &model.User{Id: userID, ClientId: "123", Role: constant.MANAGER, Status: constant.ACTIVE}
	sessionRepo := &authTestSessionRepo{getByID: map[string]string{"session-123": userID.Hex()}}
	sessions := session.NewManager("test-secret", sessionRepo, &authTestUserRepo{user: user})
	token := issueTestToken(t, sessions, user)
	user.Role = constant.USER

	r := gin.New()
	r.GET("/auth/verify", RequireSession(sessions), VerifySession())
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/auth/verify", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", w.Code, w.Body.String())
	}
	if got := w.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("expected Cache-Control no-store, got %q", got)
	}
	var resp map[string]string
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	want := map[string]string{"sessionId": "session-123", "userId": userID.Hex(), "role": constant.USER, "system": "UM", "clientId": "123"}
	for k, v := range want {
		if resp[k] != v {
			t.Fatalf("%s: expected %q, got %q (body=%s)", k, v, resp[k], w.Body.String())
		}
	}

	sessionRepo.getByID = nil
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized || !bytes.Contains(w.Body.Bytes(), []byte(errs.ErrSessionInvalid)) {
		t.Fatalf("expected 401 %s after revocation, got %d body=%s", errs.ErrSessionInvalid, w.Code, w.Body.String())
	}
}

func TestRequireSessionAnswers503WhenTheSessionStoreIsDown(t *testing.T) {
	gin.SetMode(gin.TestMode)
	user := &model.User{Id: primitive.NewObjectID(), ClientId: "123", Role: constant.ADMIN, Status: constant.ACTIVE}
	sessionRepo := &authTestSessionRepo{}
	sessions := session.NewManager("test-secret", sessionRepo, &authTestUserRepo{user: user})
	token := issueTestToken(t, sessions, user)
	sessionRepo.getErr = errors.New("dial tcp: connection refused")

	_, w := requireSessionRequest(t, sessions, "Bearer "+token)

	if w.Code != http.StatusServiceUnavailable || !bytes.Contains(w.Body.Bytes(), []byte(errs.ErrUnavailable)) {
		t.Fatalf("expected 503 %s, got %d body=%s", errs.ErrUnavailable, w.Code, w.Body.String())
	}
}

func TestExchangeSSOTicketAnswers503WhenTheTicketStoreIsDown(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/auth/exchange", strings.NewReader(`{"ticket":"t1"}`))
	c.Request.Header.Set("Content-Type", "application/json")
	sessions := session.NewManager("test-secret", &authTestSessionRepo{}, &authTestUserRepo{})

	ExchangeSSOTicket(sessions, &authTestSSOTicketRepo{err: errors.New("dial tcp: connection refused")})(c)

	if w.Code != http.StatusServiceUnavailable || !bytes.Contains(w.Body.Bytes(), []byte(errs.ErrUnavailable)) {
		t.Fatalf("expected 503 %s, got %d body=%s", errs.ErrUnavailable, w.Code, w.Body.String())
	}
}

func TestCreateSSOTicketAnswers503WhenTheTicketStoreIsDown(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/auth/sso-ticket", nil)
	sessions := session.NewManager("test-secret", &authTestSessionRepo{}, &authTestUserRepo{})

	CreateSSOTicket(sessions, &authTestSSOTicketRepo{createErr: errors.New("dial tcp: connection refused")})(c)

	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d body=%s", w.Code, w.Body.String())
	}
}
