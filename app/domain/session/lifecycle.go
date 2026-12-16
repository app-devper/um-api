package session

import (
	"errors"
	"fmt"
	"um/app/core/constant"
	"um/app/core/utils"
	"um/app/domain/model"
	"um/app/domain/repository"
)

// Why a Session could not be started.
var (
	// ErrWrongCredentials: unknown user or wrong password.
	ErrWrongCredentials = errors.New("wrong username or password")
	// ErrNotActive: the User is not ACTIVE.
	ErrNotActive = errors.New("account is not active")
	// ErrWrongSystem: the User's Client has no such System, or a SUPER asked
	// for a System other than SM.
	ErrWrongSystem = errors.New("invalid client or system")
	// ErrLocked: too many failed attempts.
	ErrLocked = errors.New("account locked due to too many failed login attempts, try again later")
	// ErrUnavailable: a store cannot be reached (lockout, sessions, users or
	// Systems). Nothing is started or admitted, and it says nothing about the
	// credentials or the Session.
	ErrUnavailable = errors.New("identity store unavailable")
)

// Why Sessions could not be ended.
var (
	// ErrNotEnded: some Sessions are still live; ending them again is safe.
	ErrNotEnded = errors.New("sessions could not be ended")
	// ErrNotFound: no such Session.
	ErrNotFound = errors.New("session not found")
	// ErrNotOwner: the Session belongs to another User.
	ErrNotOwner = errors.New("session belongs to another user")
	// ErrCurrent: the current Session is ended by logging out.
	ErrCurrent = errors.New("cannot revoke current session, use logout instead")
)

// endAttempts is how often ending a User's Sessions is tried before failing.
const endAttempts = 3

// Credentials start a Session on a System.
type Credentials struct {
	Username string
	Password string
	System   string
}

// Start authenticates credentials and starts a Session: the User exists, the
// password matches, the User is ACTIVE, the User's Client has the System,
// and a SUPER uses only System SM. Every refusal but a lockout counts toward
// the lockout; success resets it. An outage is not a refusal and counts nothing.
func (m *Manager) Start(c Credentials, meta Metadata) (string, error) {
	if m.guard == nil || m.systems == nil {
		return "", errors.New("session manager has no login (WithLogin)")
	}
	username := utils.NormalizeUsername(c.Username)
	locked, err := m.guard.IsLocked(username)
	if err != nil {
		return "", fmt.Errorf("%w: lockout: %v", ErrUnavailable, err)
	}
	if locked {
		return "", ErrLocked
	}
	user, err := m.authenticate(username, c)
	if errors.Is(err, ErrUnavailable) {
		return "", err // an outage is not a guess
	}
	if err != nil {
		_ = m.guard.RecordFailure(username)
		return "", err
	}
	_ = m.guard.Reset(username)
	return m.Issue(user, c.System, meta)
}

// ConfirmPassword checks the password of a User who already has a Session
// (POST /auth/verify-password). It goes through the login lockout: a locked
// User is refused, a wrong password counts toward the same counter as a
// failed login, and a right one resets it. An unknown User is a wrong
// credential and counts nothing, as there is no username to count against.
func (m *Manager) ConfirmPassword(userId, password string) error {
	if m.guard == nil {
		return errors.New("session manager has no login (WithLogin)")
	}
	user, err := m.userById(userId, ErrWrongCredentials)
	if err != nil {
		return err
	}
	username := utils.NormalizeUsername(user.Username)
	locked, err := m.guard.IsLocked(username)
	if err != nil {
		return fmt.Errorf("%w: lockout: %v", ErrUnavailable, err)
	}
	if locked {
		return ErrLocked
	}
	if utils.ComparePasswordAndHashedPassword(password, user.Password) != nil {
		_ = m.guard.RecordFailure(username)
		return ErrWrongCredentials
	}
	_ = m.guard.Reset(username)
	return nil
}

func (m *Manager) authenticate(username string, c Credentials) (*model.User, error) {
	user, err := m.users.GetUserByUsername(username)
	if user, err = foundUser(user, err, ErrWrongCredentials); err != nil {
		return nil, err
	}
	if utils.ComparePasswordAndHashedPassword(c.Password, user.Password) != nil {
		return nil, ErrWrongCredentials
	}
	return user, m.eligible(user, c.System)
}

// eligible applies the rules every login shares: the User is ACTIVE, the
// User's Client has the System, and a SUPER uses only System SM.
func (m *Manager) eligible(user *model.User, system string) error {
	if user.Status != constant.ACTIVE {
		return ErrNotActive
	}
	if !systemAllowed(user.Role, system) {
		return ErrWrongSystem
	}
	return m.hasSystem(user.ClientId, system)
}

// StartWithPasskey starts a Session for a User whose Passkey assertion has
// already been verified (ADR-0010). It applies the password login's rules
// except the password and the lockout: the lockout counts wrong passwords,
// and a forged assertion is not a guess that gets closer.
func (m *Manager) StartWithPasskey(userId, system string, meta Metadata) (string, error) {
	if m.systems == nil {
		return "", errors.New("session manager has no login (WithLogin)")
	}
	user, err := m.userById(userId, ErrWrongCredentials)
	if err != nil {
		return "", err
	}
	if err := m.eligible(user, system); err != nil {
		return "", err
	}
	return m.Issue(user, system, meta)
}

// Resume starts a Session on the System an SSO ticket names (ADR-0011): the
// User must still be ACTIVE and pass the login rules for that System.
func (m *Manager) Resume(userId, system string, meta Metadata) (string, error) {
	if m.systems == nil {
		return "", errors.New("session manager has no login (WithLogin)")
	}
	user, err := m.userById(userId, ErrSessionInvalid)
	if err != nil {
		return "", err
	}
	if user.Status != constant.ACTIVE {
		return "", ErrUserInactive
	}
	if err := m.eligible(user, system); errors.Is(err, ErrUnavailable) {
		return "", err
	} else if err != nil {
		return "", ErrSessionInvalid
	}
	return m.Issue(user, system, meta)
}

// systemAllowed: SUPER uses only System SM (CONTEXT: Role).
func systemAllowed(role, system string) bool {
	return role != constant.SUPER || system == constant.SuperSystem
}

// End ends one Session (logout).
func (m *Manager) End(sessionId string) error {
	if err := m.sessions.RemoveSessionById(sessionId); err != nil {
		return sessionStoreError(err)
	}
	return nil
}

// EndOther ends another Session of the same User.
func (m *Manager) EndOther(userId, currentSessionId, targetId string) error {
	if targetId == currentSessionId {
		return ErrCurrent
	}
	target, err := m.sessions.GetSessionById(targetId)
	if repository.SessionGone(err) {
		return ErrNotFound
	}
	if err != nil {
		return sessionStoreError(err)
	}
	if target.UserId != userId {
		return ErrNotOwner
	}
	return m.End(targetId)
}

// EndAll ends every Session of a User except keep ("" ends all). It retries,
// and reports ErrNotEnded if any Session is still live, so the caller can
// fail its command instead of leaving services trusting old claims
// (ADR-0003).
func (m *Manager) EndAll(userId, keep string) (int, error) {
	total := 0
	var last error
	for i := 0; i < endAttempts; i++ {
		n, err := m.sessions.RevokeOtherSessions(userId, keep)
		total += n
		if err == nil {
			return total, nil
		}
		last = err
	}
	return total, fmt.Errorf("%w: %v", ErrNotEnded, last)
}

// List lists a User's live Sessions, marking the current one.
func (m *Manager) List(userId, currentSessionId string) ([]repository.SessionInfo, error) {
	items, err := m.sessions.ListUserSessions(userId, currentSessionId)
	if err != nil {
		return nil, sessionStoreError(err)
	}
	return items, nil
}
