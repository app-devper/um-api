package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"
	"um/db"

	"github.com/go-redis/redis/v8"
	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
)

const (
	sessionPrefix      = "session:"
	userSessionsPrefix = "user_sessions:"
)

type SessionMetadata struct {
	UserAgent string
	IPAddress string
	System    string
}

// SessionData is stored as JSON at "session:<sessionId>". pharmacy-api reads
// this key directly (ADR-0003): the key prefix and the userId/system fields
// are a cross-service contract.
type SessionData struct {
	UserId       string    `json:"userId"`
	CreatedAt    time.Time `json:"createdAt"`
	LastActivity time.Time `json:"lastActivity"`
	UserAgent    string    `json:"userAgent"`
	IPAddress    string    `json:"ipAddress"`
	System       string    `json:"system"`
}

type SessionInfo struct {
	SessionId    string    `json:"sessionId"`
	CreatedAt    time.Time `json:"createdAt"`
	LastActivity time.Time `json:"lastActivity"`
	UserAgent    string    `json:"userAgent"`
	IPAddress    string    `json:"ipAddress"`
	System       string    `json:"system"`
	Current      bool      `json:"current"`
}

type sessionEntity struct {
	rdb *redis.Client
}

type ISession interface {
	CreateSession(userId string, expiration time.Duration, metadata SessionMetadata) (string, error)
	UpdateSessionExpireById(sessionId string, expiration time.Duration) error
	RemoveSessionById(sessionId string) error
	GetSessionById(sessionId string) (*SessionData, error)
	ListUserSessions(userId string, currentSessionId string) ([]SessionInfo, error)
	RevokeOtherSessions(userId string, currentSessionId string) (int, error)
}

var errSessionUnreadable = errors.New("session record unreadable")

// SessionGone reports whether err means the Session can never be used again:
// it was revoked, it expired, or its record is unreadable. Any other error
// means the store could not answer.
func SessionGone(err error) bool {
	return errors.Is(err, redis.Nil) || errors.Is(err, errSessionUnreadable)
}

func NewSessionEntity(resource *db.Resource) ISession {
	return &sessionEntity{rdb: resource.RdDB}
}

func (e *sessionEntity) CreateSession(userId string, expiration time.Duration, metadata SessionMetadata) (string, error) {
	logrus.Info("CreateSession")
	ctx := context.Background()
	sessionId := uuid.New().String()
	now := time.Now()
	data := SessionData{
		UserId:       userId,
		CreatedAt:    now,
		LastActivity: now,
		UserAgent:    metadata.UserAgent,
		IPAddress:    metadata.IPAddress,
		System:       metadata.System,
	}
	body, err := json.Marshal(data)
	if err != nil {
		return "", err
	}
	if err := e.rdb.Set(ctx, sessionPrefix+sessionId, body, expiration).Err(); err != nil {
		return "", err
	}
	pipe := e.rdb.TxPipeline()
	pipe.SAdd(ctx, userSessionsPrefix+userId, sessionId)
	pipe.Expire(ctx, userSessionsPrefix+userId, expiration)
	if _, err := pipe.Exec(ctx); err != nil {
		return "", err
	}
	return sessionId, nil
}

func (e *sessionEntity) GetSessionById(sessionId string) (*SessionData, error) {
	logrus.Info("GetSessionById")
	return e.loadSession(sessionId)
}

func (e *sessionEntity) UpdateSessionExpireById(sessionId string, expiration time.Duration) error {
	logrus.Info("UpdateSessionExpireById")
	ctx := context.Background()
	data, err := e.loadSession(sessionId)
	if err != nil {
		return err
	}
	data.LastActivity = time.Now()
	body, err := json.Marshal(data)
	if err != nil {
		return err
	}
	// Only while it still exists: a Session revoked since the read must stay revoked.
	kept, err := e.rdb.SetXX(ctx, sessionPrefix+sessionId, body, expiration).Result()
	if err != nil {
		return err
	}
	if !kept {
		return redis.Nil
	}
	if err := e.rdb.Expire(ctx, userSessionsPrefix+data.UserId, expiration).Err(); err != nil {
		return err
	}
	return nil
}

func (e *sessionEntity) RemoveSessionById(sessionId string) error {
	logrus.Info("RemoveSessionById")
	ctx := context.Background()
	data, err := e.loadSession(sessionId)
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return nil
		}
		return err
	}
	if _, err := e.rdb.Del(ctx, sessionPrefix+sessionId).Result(); err != nil {
		return err
	}
	e.rdb.SRem(ctx, userSessionsPrefix+data.UserId, sessionId)
	return nil
}

func (e *sessionEntity) ListUserSessions(userId string, currentSessionId string) ([]SessionInfo, error) {
	ctx := context.Background()
	ids, err := e.rdb.SMembers(ctx, userSessionsPrefix+userId).Result()
	if err != nil {
		return nil, err
	}
	items := make([]SessionInfo, 0, len(ids))
	for _, id := range ids {
		data, err := e.loadSession(id)
		if err != nil {
			if errors.Is(err, redis.Nil) {
				e.rdb.SRem(ctx, userSessionsPrefix+userId, id)
				continue
			}
			if !SessionGone(err) {
				return nil, err
			}
			logrus.Warn("loadSession error: ", err)
			continue
		}
		items = append(items, SessionInfo{
			SessionId:    id,
			CreatedAt:    data.CreatedAt,
			LastActivity: data.LastActivity,
			UserAgent:    data.UserAgent,
			IPAddress:    data.IPAddress,
			System:       data.System,
			Current:      id == currentSessionId,
		})
	}
	return items, nil
}

func (e *sessionEntity) RevokeOtherSessions(userId string, currentSessionId string) (int, error) {
	ctx := context.Background()
	ids, err := e.rdb.SMembers(ctx, userSessionsPrefix+userId).Result()
	if err != nil {
		return 0, err
	}
	count, failed := 0, 0
	for _, id := range ids {
		if id == currentSessionId {
			continue
		}
		if _, err := e.rdb.Del(ctx, sessionPrefix+id).Result(); err != nil {
			logrus.Warn("revoke session del error: ", err)
			failed++
			continue
		}
		e.rdb.SRem(ctx, userSessionsPrefix+userId, id)
		count++
	}
	if failed > 0 {
		return count, fmt.Errorf("%d session(s) could not be revoked", failed)
	}
	return count, nil
}

func (e *sessionEntity) loadSession(sessionId string) (*SessionData, error) {
	ctx := context.Background()
	raw, err := e.rdb.Get(ctx, sessionPrefix+sessionId).Result()
	if err != nil {
		return nil, err
	}
	data := SessionData{}
	if err := json.Unmarshal([]byte(raw), &data); err != nil {
		return nil, fmt.Errorf("%w: %v", errSessionUnreadable, err)
	}
	return &data, nil
}
