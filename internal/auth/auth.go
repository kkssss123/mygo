package auth

import (
	"bytes"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
)

var (
	ErrAlreadyInitialized = errors.New("auth already initialized")
	ErrNotInitialized     = errors.New("auth not initialized")
	ErrInvalidPassword    = errors.New("invalid password")
	ErrWeakPassword       = errors.New("password does not meet requirements")
)

func Reset(filePath string) error {
	if filePath == "" {
		return errors.New("auth file path is required")
	}
	if err := os.Remove(filePath); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("remove auth file: %w", err)
	}
	return nil
}

type Manager struct {
	mu           sync.RWMutex
	filePath     string
	sessionTTL   time.Duration
	passwordHash []byte
	sessions     map[string]time.Time
	cost         int
}

func Load(filePath string, sessionTTL time.Duration) (*Manager, error) {
	if filePath == "" {
		return nil, errors.New("auth file path is required")
	}
	if sessionTTL <= 0 {
		return nil, errors.New("session TTL must be positive")
	}

	m := &Manager{
		filePath:   filePath,
		sessionTTL: sessionTTL,
		sessions:   make(map[string]time.Time),
		cost:       bcrypt.DefaultCost,
	}

	b, err := os.ReadFile(filePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return m, nil
		}
		return nil, fmt.Errorf("read auth file: %w", err)
	}

	hashBytes := bytes.TrimSpace(b)
	if len(hashBytes) == 0 {
		return nil, errors.New("auth file is empty")
	}
	if _, err := bcrypt.Cost(hashBytes); err != nil {
		return nil, fmt.Errorf("invalid hash format: %w", err)
	}

	m.passwordHash = hashBytes
	return m, nil
}

func (m *Manager) IsInitialized() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.passwordHash) > 0
}

func (m *Manager) Setup(pw string) error {
	return m.setPassword(pw, false)
}

func (m *Manager) ChangePassword(currPw, newPw string) error {
	if err := m.Verify(currPw); err != nil {
		return err
	}
	if currPw == newPw {
		return nil
	}
	return m.setPassword(newPw, true)
}

func (m *Manager) Verify(pw string) error {
	m.mu.RLock()
	hash := m.passwordHash
	m.mu.RUnlock()

	if len(hash) == 0 {
		return ErrNotInitialized
	}

	if err := bcrypt.CompareHashAndPassword(hash, []byte(pw)); err != nil {
		if errors.Is(err, bcrypt.ErrMismatchedHashAndPassword) || errors.Is(err, bcrypt.ErrPasswordTooLong) {
			return ErrInvalidPassword
		}
		return fmt.Errorf("compare password: %w", err)
	}

	return nil
}

func (m *Manager) setPassword(pw string, overwrite bool) error {
	if len(pw) < 8 {
		return ErrWeakPassword
	}
	if !overwrite && m.IsInitialized() {
		return ErrAlreadyInitialized
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(pw), m.cost)
	if err != nil {
		if errors.Is(err, bcrypt.ErrPasswordTooLong) {
			return ErrWeakPassword
		}
		return fmt.Errorf("generate hash: %w", err)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if !overwrite && len(m.passwordHash) > 0 {
		return ErrAlreadyInitialized
	}

	if err := m.saveLocked(hash); err != nil {
		return err
	}

	m.passwordHash = hash
	if overwrite {
		clear(m.sessions)
	}
	return nil
}

func (m *Manager) saveLocked(hash []byte) error {
	dir := filepath.Dir(m.filePath)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return fmt.Errorf("create auth directory: %w", err)
	}

	tmp, err := os.CreateTemp(dir, ".auth-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp auth file: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	if _, err := tmp.Write(hash); err != nil {
		tmp.Close()
		return fmt.Errorf("write temp auth file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("sync temp auth file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp auth file: %w", err)
	}

	if err := os.Rename(tmpName, m.filePath); err != nil {
		return fmt.Errorf("rename auth file: %w", err)
	}
	return nil
}

func (m *Manager) CreateSession() (string, time.Time) {
	token := rand.Text()
	now := time.Now()
	expiresAt := time.Now().Add(m.sessionTTL)

	m.mu.Lock()
	defer m.mu.Unlock()

	for t, exp := range m.sessions {
		if !now.Before(exp) {
			delete(m.sessions, t)
		}
	}

	m.sessions[token] = expiresAt
	return token, expiresAt
}

func (m *Manager) ValidateSession(token string) bool {
	if len(token) < 26 {
		return false
	}

	m.mu.RLock()
	exp, ok := m.sessions[token]
	m.mu.RUnlock()

	if !ok {
		return false
	}
	return time.Now().Before(exp)
}

func (m *Manager) RevokeSession(token string) {
	m.mu.Lock()
	delete(m.sessions, token)
	m.mu.Unlock()
}
