package middlewares

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/gin-gonic/gin"
	"github.com/go-redis/redis/v8"
)

// If the Expire after the first Incr ever fails, the counter has no TTL and
// would refuse its key forever; the next request must give it one.
func TestRateLimitKeyWithoutExpiryGetsOne(t *testing.T) {
	gin.SetMode(gin.TestMode)
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	r := gin.New()
	r.Use(func(ctx *gin.Context) { ctx.Set(UserId, "alice") })
	r.POST("/probe", RateLimiterPerUser(rdb, 5, time.Minute), func(c *gin.Context) { c.Status(http.StatusOK) })
	key := "rate_limit:/probe:user:alice"
	if err := mr.Set(key, "99"); err != nil {
		t.Fatal(err)
	}

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/probe", nil))

	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 while over the limit, got %d", w.Code)
	}
	if ttl := mr.TTL(key); ttl <= 0 || ttl > time.Minute {
		t.Fatalf("the stuck key must expire within the window, TTL is %v", ttl)
	}
}

func TestRateLimitAllowsUpToMaxThenRefuses(t *testing.T) {
	gin.SetMode(gin.TestMode)
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	r := gin.New()
	r.POST("/probe", RateLimiter(rdb, 2, time.Minute), func(c *gin.Context) { c.Status(http.StatusOK) })
	codes := []int{}

	for i := 0; i < 3; i++ {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/probe", nil))
		codes = append(codes, w.Code)
	}

	want := []int{http.StatusOK, http.StatusOK, http.StatusTooManyRequests}
	for i := range want {
		if codes[i] != want[i] {
			t.Fatalf("request %d: expected %d, got %d (all: %v)", i+1, want[i], codes[i], codes)
		}
	}
	if ttl := mr.TTL("rate_limit:/probe:" + "192.0.2.1"); ttl <= 0 {
		t.Fatalf("the counter must expire, TTL is %v", ttl)
	}
}
