package session

import (
	"errors"
	"testing"
	"um/app/core/constant"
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
		"unknown user":       `{"userId":"zzzzzzzzzzzzzzzzzzzzzzzz","system":"UM"}`,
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

// outage switches the user and System stores off.
type outage struct {
	loginUsers
	down bool
}

var errStoreDown = errors.New("server selection timeout")

func (o *outage) GetUserById(id string) (*model.User, error) {
	if o.down {
		return nil, errStoreDown
	}
	return o.loginUsers.GetUserById(id)
}

func (o *outage) GetUserByUsername(username string) (*model.User, error) {
	if o.down {
		return nil, errStoreDown
	}
	return o.loginUsers.GetUserByUsername(username)
}

// brokenSystems is a System store that cannot be reached.
type brokenSystems struct{ repository.ISystem }

func (brokenSystems) GetSystem(string, string) (*model.System, error) { return nil, errStoreDown }

func (brokenSystems) GetSystemsByClientId(string) ([]model.System, error) { return nil, errStoreDown }

func wantUnavailable(t *testing.T, what string, err error) {
	t.Helper()
	if !errors.Is(err, ErrUnavailable) {
		t.Errorf("%s: got %v, want ErrUnavailable", what, err)
	}
}

func TestEveryUserLookupReportsAnOutage(t *testing.T) {
	l := newLogin(t)
	u := l.user(t, "alice", constant.ADMIN, "123", constant.ACTIVE)
	users := &outage{loginUsers: *l.users, down: true}
	l.m.users = users
	id := u.Id.Hex()

	// More tries than the lockout allows: none of them may count.
	for i := 0; i < 10; i++ {
		_, err := l.start("alice", "right-password", "POS")
		wantUnavailable(t, "Start", err)
	}
	_, err := l.m.StartWithPasskey(id, "POS", Metadata{})
	wantUnavailable(t, "StartWithPasskey", err)
	_, err = l.m.Resume(id, "POS", Metadata{})
	wantUnavailable(t, "Resume", err)
	_, err = l.m.Launchable(id, "POS")
	wantUnavailable(t, "Launchable", err)
	wantUnavailable(t, "Admit", l.m.Admit(id, "POS"))

	users.down = false
	if _, err := l.start("alice", "right-password", "POS"); err != nil {
		t.Fatalf("the outage counted toward the lockout: %v", err)
	}
}

func TestEverySystemLookupReportsAnOutage(t *testing.T) {
	l := newLogin(t)
	u := l.user(t, "alice", constant.ADMIN, "123", constant.ACTIVE)
	l.m.systems = brokenSystems{}
	l.m.catalog = &catalog{}
	id := u.Id.Hex()

	_, err := l.start("alice", "right-password", "POS")
	wantUnavailable(t, "Start", err)
	_, err = l.m.Resume(id, "POS", Metadata{})
	wantUnavailable(t, "Resume", err)
	_, err = l.m.Launchable(id, "POS")
	wantUnavailable(t, "Launchable", err)
	wantUnavailable(t, "Admit", l.m.Admit(id, "POS"))
}

func TestEndingAndListingReportAnOutage(t *testing.T) {
	m, store, user := setup(t, "test-secret")
	_, _ = m.Issue(user, "UM", Metadata{})
	store.mr.SetError("LOADING redis is loading")

	wantUnavailable(t, "End", m.End("s1"))
	wantUnavailable(t, "EndOther", m.EndOther(user.Id.Hex(), "current", "other"))
	_, err := m.List(user.Id.Hex(), "current")
	wantUnavailable(t, "List", err)
}
