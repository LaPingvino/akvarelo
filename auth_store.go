package main

// auth_store.go — persistent credential storage for the single-user passkey auth.
//
// Data is written to .akvarelo-auth.json in the working directory.

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"os"
	"sync"
	"time"

	"github.com/go-webauthn/webauthn/webauthn"
)

const authStoreFile = ".akvarelo-auth.json"

// authStore holds the single user's credentials and sessions.
type authStore struct {
	mu          sync.RWMutex
	data        authData
	sessions    map[string]authSession          // in-memory cookie sessions
	waaSessions map[string]webauthn.SessionData // in-memory WebAuthn ceremony sessions
}

type authData struct {
	UserID      []byte                `json:"user_id"`
	Credentials []webauthn.Credential `json:"credentials"`
}

type authSession struct {
	Expires time.Time
}

var store = &authStore{
	sessions:    make(map[string]authSession),
	waaSessions: make(map[string]webauthn.SessionData),
}

func (s *authStore) load() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := os.ReadFile(authStoreFile)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(data, &s.data)
}

func (s *authStore) save() error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	data, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(authStoreFile, data, 0600)
}

func (s *authStore) hasCredentials() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.data.Credentials) > 0
}

func (s *authStore) getOrCreateUserID() []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.data.UserID) == 0 {
		id := make([]byte, 32)
		rand.Read(id)
		s.data.UserID = id
	}
	return s.data.UserID
}

func (s *authStore) addCredential(cred *webauthn.Credential) error {
	s.mu.Lock()
	s.data.Credentials = append(s.data.Credentials, *cred)
	s.mu.Unlock()
	return s.save()
}

func (s *authStore) updateCredential(cred *webauthn.Credential) error {
	s.mu.Lock()
	for i, c := range s.data.Credentials {
		if string(c.ID) == string(cred.ID) {
			s.data.Credentials[i] = *cred
			break
		}
	}
	s.mu.Unlock()
	return s.save()
}

// --- WebAuthn User interface ---

type akvareloUser struct{}

func (u akvareloUser) WebAuthnID() []byte          { return store.getOrCreateUserID() }
func (u akvareloUser) WebAuthnName() string        { return "admin" }
func (u akvareloUser) WebAuthnDisplayName() string { return "Akvarelo Admin" }
func (u akvareloUser) WebAuthnCredentials() []webauthn.Credential {
	store.mu.RLock()
	defer store.mu.RUnlock()
	return store.data.Credentials
}

// --- Cookie session helpers ---

func (s *authStore) createSession() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	token := hex.EncodeToString(b)
	s.mu.Lock()
	s.sessions[token] = authSession{Expires: time.Now().Add(24 * time.Hour)}
	s.mu.Unlock()
	return token, nil
}

func (s *authStore) validSession(token string) bool {
	s.mu.RLock()
	sess, ok := s.sessions[token]
	s.mu.RUnlock()
	return ok && time.Now().Before(sess.Expires)
}

func (s *authStore) deleteSession(token string) {
	s.mu.Lock()
	delete(s.sessions, token)
	s.mu.Unlock()
}

// WebAuthn ceremony session (not the cookie session).
func (s *authStore) setWaaSession(key string, sd webauthn.SessionData) {
	s.mu.Lock()
	s.waaSessions[key] = sd
	s.mu.Unlock()
}

func (s *authStore) getWaaSession(key string) (webauthn.SessionData, bool) {
	s.mu.RLock()
	sd, ok := s.waaSessions[key]
	s.mu.RUnlock()
	return sd, ok
}

func (s *authStore) deleteWaaSession(key string) {
	s.mu.Lock()
	delete(s.waaSessions, key)
	s.mu.Unlock()
}
