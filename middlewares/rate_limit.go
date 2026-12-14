package middlewares

import (
	"context"
	"fmt"
	"net/http"
	"time"
	"um/app/core/errs"

	"github.com/gin-gonic/gin"
	"github.com/go-redis/redis/v8"
	"github.com/sirupsen/logrus"
)

// RateLimiter returns a middleware that limits requests per IP using Redis.
// maxAttempts: max requests allowed in the window.
// window: time window for the rate limit.
func RateLimiter(rdb *redis.Client, maxAttempts int, window time.Duration) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		limit(ctx, rdb, fmt.Sprintf("rate_limit:%s:%s", ctx.FullPath(), ctx.ClientIP()), maxAttempts, window)
	}
}

// RateLimiterPerUser limits requests per signed-in User, for routes behind
// RequireSession. The service sees every request from the gateway's address,
// so a limit per IP there would be one limit shared by all Users.
func RateLimiterPerUser(rdb *redis.Client, maxAttempts int, window time.Duration) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		limit(ctx, rdb, fmt.Sprintf("rate_limit:%s:user:%s", ctx.FullPath(), ctx.GetString(UserId)), maxAttempts, window)
	}
}

// Every route that compares a signed-in User's current password shares one
// budget, so spreading guesses across those routes does not multiply it.
const (
	passwordCheckAttempts = 5
	passwordCheckWindow   = time.Minute
)

// PasswordCheckLimiter limits password checks per signed-in User across all
// routes it is mounted on, for routes behind RequireSession.
func PasswordCheckLimiter(rdb *redis.Client) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		limit(ctx, rdb, "rate_limit:password_check:user:"+ctx.GetString(UserId), passwordCheckAttempts, passwordCheckWindow)
	}
}

// limit counts the request under key and refuses it with 429 once the key has
// had more than maxAttempts requests in the window.
func limit(ctx *gin.Context, rdb *redis.Client, key string, maxAttempts int, window time.Duration) {
	count, err := countInWindow(context.Background(), rdb, key, window)
	if err != nil {
		logrus.Errorf("rate limit %s: %v", key, err)
		errs.Response(ctx, http.StatusServiceUnavailable, errs.New(errs.ErrInternal, "service temporarily unavailable"))
		return
	}

	if count > int64(maxAttempts) {
		errs.Response(ctx, http.StatusTooManyRequests, errs.New(errs.ErrRateLimited, "too many requests, please try again later"))
		return
	}

	ctx.Next()
}

// noExpiry is the TTL Redis reports for a key that exists without one.
const noExpiry = -1 * time.Nanosecond

// countInWindow increments key and makes sure it expires within window. The
// TTL is set when the key is new and again whenever it has none, so a failed
// Expire can never leave a counter that refuses its key forever; that failure
// is logged and the request still counts, since the next one repairs the TTL.
// TTL rather than EXPIRE NX keeps this working on Redis older than 7.
func countInWindow(c context.Context, rdb *redis.Client, key string, window time.Duration) (int64, error) {
	pipe := rdb.TxPipeline()
	incr := pipe.Incr(c, key)
	ttl := pipe.TTL(c, key)
	if _, err := pipe.Exec(c); err != nil {
		return 0, fmt.Errorf("count: %w", err)
	}
	if ttl.Val() == noExpiry {
		if err := rdb.Expire(c, key, window).Err(); err != nil {
			logrus.Warnf("rate limit %s: expire: %v", key, err)
		}
	}
	return incr.Val(), nil
}
