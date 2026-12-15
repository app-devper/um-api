package session

import (
	"errors"
	"fmt"
	"um/app/domain/model"
	"um/app/domain/repository"

	"go.mongodb.org/mongo-driver/mongo"
)

// The helpers here tell a record that is gone from a store that cannot answer.
// Callers are signed out or refused on the first and retry on the second.

// sessionStoreError maps an error from the session store.
func sessionStoreError(err error) error {
	if repository.SessionGone(err) {
		return fmt.Errorf("%w: %v", ErrSessionInvalid, err)
	}
	return fmt.Errorf("%w: session: %v", ErrUnavailable, err)
}

// foundUser maps a user lookup: gone is the caller's refusal when no usable
// User is there.
func foundUser(user *model.User, err, gone error) (*model.User, error) {
	if repository.UserGone(err) || (err == nil && user == nil) {
		return nil, gone
	}
	if err != nil {
		return nil, fmt.Errorf("%w: user: %v", ErrUnavailable, err)
	}
	return user, nil
}

// userById finds a User by id, or returns gone when there is none.
func (m *Manager) userById(id string, gone error) (*model.User, error) {
	user, err := m.users.GetUserById(id)
	return foundUser(user, err, gone)
}

// hasSystem checks a Client has a System.
func (m *Manager) hasSystem(clientId, system string) error {
	found, err := m.systems.GetSystem(clientId, system)
	if errors.Is(err, mongo.ErrNoDocuments) || (err == nil && found == nil) {
		return ErrWrongSystem
	}
	if err != nil {
		return fmt.Errorf("%w: system: %v", ErrUnavailable, err)
	}
	return nil
}
