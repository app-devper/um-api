package session

import (
	"errors"
	"testing"
	"um/app/domain/model"
	"um/app/domain/repository"
)

// brokenUsers is a user store that cannot be reached.
type brokenUsers struct{ repository.IUser }

func (brokenUsers) GetUserById(string) (*model.User, error) {
	return nil, errors.New("server selection timeout")
}

func TestVerifyReportsAnUnreachableSessionStore(t *testing.T) {
	m, store, user := setup(t, "test-secret")
	token, _ := m.Issue(user, "UM", Metadata{})
	store.mr.SetError("LOADING redis is loading")

	_, err := m.Verify(token)

	if !errors.Is(err, ErrUnavailable) || errors.Is(err, ErrSessionInvalid) {
		t.Fatalf("got %v, want ErrUnavailable", err)
	}
}

func TestVerifyReportsAnUnreachableUserStore(t *testing.T) {
	m, store, user := setup(t, "test-secret")
	token, _ := m.Issue(user, "UM", Metadata{})

	_, err := NewManager("test-secret", store, brokenUsers{}).Verify(token)

	if !errors.Is(err, ErrUnavailable) || errors.Is(err, ErrSessionInvalid) {
		t.Fatalf("got %v, want ErrUnavailable", err)
	}
}

func TestVerifyRejectsRecordsThatCanNeverBeRead(t *testing.T) {
	for name, record := range map[string]string{
		"unreadable session": "not json",
		"malformed user id":  `{"userId":"not-an-object-id","system":"UM"}`,
	} {
		t.Run(name, func(t *testing.T) {
			m, store, user := setup(t, "test-secret")
			token, _ := m.Issue(user, "UM", Metadata{})
			p, err := m.Verify(token)
			if err != nil {
				t.Fatalf("verify: %v", err)
			}
			_ = store.mr.Set("session:"+p.SessionId, record)

			if _, err := m.Verify(token); !errors.Is(err, ErrSessionInvalid) {
				t.Fatalf("got %v, want ErrSessionInvalid", err)
			}
		})
	}
}

func TestRenewTellsARevokedSessionFromAnOutage(t *testing.T) {
	m, store, user := setup(t, "test-secret")
	token, _ := m.Issue(user, "UM", Metadata{})
	p, _ := m.Verify(token)

	store.mr.SetError("LOADING redis is loading")
	if _, err := m.Renew(p); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("outage: got %v, want ErrUnavailable", err)
	}
	store.mr.SetError("")
	store.mr.FlushAll()
	if _, err := m.Renew(p); !errors.Is(err, ErrSessionInvalid) {
		t.Fatalf("revoked: got %v, want ErrSessionInvalid", err)
	}
}
