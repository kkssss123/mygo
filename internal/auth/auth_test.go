package auth_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kkssss123/mygo/internal/auth"
	"golang.org/x/crypto/bcrypt"
)

const pw = "valid-password"

func TestSetupAndReload(t *testing.T) {
	tmpPath := filepath.Join(t.TempDir(), "mygo", ".auth")

	m, err := auth.Load(tmpPath, time.Hour)
	if err != nil {
		t.Fatalf("Load() unexpected error: %v", err)
	}
	m.SetCost(bcrypt.MinCost)
	if m.IsInitialized() {
		t.Fatal("IsInitialized() = true before Setup, want false")
	}
	if err := m.Verify("not-initialized"); !errors.Is(err, auth.ErrNotInitialized) {
		t.Fatalf("Verify() error = %v, want ErrNotInitialized", err)
	}

	if err := m.Setup(pw); err != nil {
		t.Fatalf("Setup() unexpected error: %v", err)
	}
	if !m.IsInitialized() {
		t.Fatal("IsInitialized() = false after Setup, want true")
	}
	if err := m.Setup("invalid-password"); !errors.Is(err, auth.ErrAlreadyInitialized) {
		t.Fatalf("second Setup() error = %v, want ErrAlreadyInitialized", err)
	}

	m, err = auth.Load(tmpPath, time.Hour)
	if err != nil {
		t.Fatalf("reload Load() unexpected error: %v", err)
	}
	if !m.IsInitialized() {
		t.Fatal("IsInitialized() = false after reload, want true")
	}
	if err := m.Verify(pw); err != nil {
		t.Fatalf("Verify() unexpected error: %v", err)
	}
}

func TestPasswordValidationAndVerify(t *testing.T) {
	tmpPath := filepath.Join(t.TempDir(), "mygo", ".auth")

	m, err := auth.Load(tmpPath, time.Hour)
	if err != nil {
		t.Fatalf("Load() unexpected error: %v", err)
	}
	m.SetCost(bcrypt.MinCost)

	for _, bad := range []string{"shortpw", strings.Repeat("a", 73)} {
		if err := m.Setup(bad); !errors.Is(err, auth.ErrWeakPassword) {
			t.Fatalf("Setup(%d bytes) got = %v, want ErrWeakPassword", len(bad), err)
		}
	}

	if err := m.Setup(pw); err != nil {
		t.Fatalf("Setup() unexpected error: %v", err)
	}

	tests := []struct {
		name string
		pw   string
		want error
	}{
		{
			name: "reject password shorter than 8 characters",
			pw:   "shortpw",
			want: auth.ErrInvalidPassword,
		},
		{
			name: "reject password longer than 72 bytes",
			pw:   strings.Repeat("a", 73),
			want: auth.ErrInvalidPassword,
		},
		{
			name: "reject invalid password",
			pw:   "invalid-password",
			want: auth.ErrInvalidPassword,
		},
		{
			name: "accept valid password",
			pw:   pw,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := m.Verify(tt.pw)
			if !errors.Is(got, tt.want) {
				t.Errorf("Verify() got = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestChangePassword(t *testing.T) {
	tmpPath := filepath.Join(t.TempDir(), "mygo", ".auth")

	m, err := auth.Load(tmpPath, time.Hour)
	if err != nil {
		t.Fatalf("Load() unexpected error: %v", err)
	}
	m.SetCost(bcrypt.MinCost)

	if err := m.ChangePassword(pw, "new-valid-password"); !errors.Is(err, auth.ErrNotInitialized) {
		t.Fatalf("ChangePassword() before Setup got = %v, want ErrNotInitialized", err)
	}

	if err := m.Setup(pw); err != nil {
		t.Fatalf("Setup() unexpected error: %v", err)
	}

	token, _ := m.CreateSession()
	if !m.ValidateSession(token) {
		t.Fatal("ValidateSession() = false, want true before ChangePassword")
	}

	if err := m.ChangePassword(pw, pw); err != nil {
		t.Fatalf("ChangePassword() with same password unexpected error: %v", err)
	}
	if !m.ValidateSession(token) {
		t.Fatalf("ValidateSession() = false after ChangePassword with same password, want false")
	}

	invalidCases := []struct {
		name   string
		currPw string
		newPw  string
		want   error
	}{
		{
			name:   "reject wrong current password",
			currPw: "wrong-password",
			newPw:  "new-valid-password",
			want:   auth.ErrInvalidPassword,
		},
		{
			name:   "reject new password shorter than 8 characters",
			currPw: pw,
			newPw:  "shortpw",
			want:   auth.ErrWeakPassword,
		},
		{
			name:   "reject new password longer than 72 bytes",
			currPw: pw,
			newPw:  strings.Repeat("a", 73),
			want:   auth.ErrWeakPassword,
		},
	}

	for _, tt := range invalidCases {
		t.Run(tt.name, func(t *testing.T) {
			if got := m.ChangePassword(tt.currPw, tt.newPw); !errors.Is(got, tt.want) {
				t.Errorf("ChangePassword() got = %v, want %v", got, tt.want)
			}
			if !m.ValidateSession(token) {
				t.Error("ValidateSession() = false after failed ChangePassword, want true")
			}
		})
	}

	const newPw = "updated-strong-password"
	if err := m.ChangePassword(pw, newPw); err != nil {
		t.Fatalf("ChangePassword() unexpected error: %v", err)
	}

	if err := m.Verify(pw); !errors.Is(err, auth.ErrInvalidPassword) {
		t.Errorf("Verify(oldPw) got = %v, want ErrInvalidPassword", err)
	}
	if err := m.Verify(newPw); err != nil {
		t.Errorf("Verify(newPw) unexpected error: %v", err)
	}
	if m.ValidateSession(token) {
		t.Error("ValidateSession() = true after ChangePassword, want false")
	}

	m, err = auth.Load(tmpPath, time.Hour)
	if err != nil {
		t.Fatalf("reload Load() unexpected error: %v", err)
	}
	if err := m.Verify(newPw); err != nil {
		t.Errorf("Verify(newPw) unexpected error: %v", err)
	}
}

func TestSessionLifecycleAndTTL(t *testing.T) {
	tmpPath := filepath.Join(t.TempDir(), "mygo", ".auth")

	m, err := auth.Load(tmpPath, time.Hour)
	if err != nil {
		t.Fatalf("Load() unexpected error: %v", err)
	}
	m.SetCost(bcrypt.MinCost)

	if m.ValidateSession("") || m.ValidateSession("too-short") || m.ValidateSession(strings.Repeat("A", 26)) {
		t.Fatal("ValidateSession() = true for invalid/unknown token, want false")
	}

	t1, exp := m.CreateSession()
	if len(t1) < 26 {
		t.Fatalf("CreateSession() = true for invalid/unknown token, want false")
	}
	if !time.Now().Before(exp) {
		t.Fatalf("CreateSession() expiresAt = %v, want future time", exp)
	}
	if !m.ValidateSession(t1) {
		t.Fatal("ValidateSession(t1) = false, want true")
	}

	m.RevokeSession(t1)
	if m.ValidateSession(t1) {
		t.Fatal("ValidateSession(t1) = true after RevokeSession, want false")
	}

	m, err = auth.Load(tmpPath, 10*time.Millisecond)
	if err != nil {
		t.Fatalf("Load() unexpected error: %v", err)
	}
	m.SetCost(bcrypt.MinCost)
	t2, _ := m.CreateSession()
	time.Sleep(10 * time.Millisecond)
	if m.ValidateSession(t2) {
		t.Fatal("ValidateSession(t2) = true after TTL expired, want false")
	}
}

func TestConcurrentAccess(t *testing.T) {
	tmpPath := filepath.Join(t.TempDir(), "mygo", ".auth")

	m, err := auth.Load(tmpPath, time.Hour)
	if err != nil {
		t.Fatalf("Load() unexpected error: %v", err)
	}
	m.SetCost(bcrypt.MinCost)

	const goroutines = 8
	var wg sync.WaitGroup
	errs := make(chan error, goroutines)

	for range goroutines {
		wg.Go(func() {
			errs <- m.Setup(pw)
		})
	}
	wg.Wait()
	close(errs)

	successCount := 0
	for err := range errs {
		if err == nil {
			successCount++
		} else if !errors.Is(err, auth.ErrAlreadyInitialized) {
			t.Fatalf("unexpected Setup() error: %v", err)
		}
	}
	if successCount != 1 {
		t.Fatalf("Setup() succeeded %d times, want 1", successCount)
	}

	for i := range goroutines {
		wg.Go(func() {
			m.Verify(pw)
			t, _ := m.CreateSession()
			m.ValidateSession(t)
			if i == 0 {
				m.ChangePassword(pw, "concurrent-new-pw")
			}
			m.RevokeSession(t)
		})
	}
	wg.Wait()
}

func TestReset(t *testing.T) {
	t.Run("removes existing auth file and resets initialization state", func(t *testing.T) {
		authPath := filepath.Join(t.TempDir(), "mygo", ".auth")
		mgr, err := auth.Load(authPath, time.Hour)
		if err != nil {
			t.Fatalf("Load() failed: %v", err)
		}
		if err := mgr.Setup("password-123"); err != nil {
			t.Fatalf("Setup() failed: %v", err)
		}

		if err := auth.Reset(authPath); err != nil {
			t.Fatalf("Reset() failed: %v", err)
		}
		if _, err := os.Stat(authPath); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("expected auth file to be removed, stat err = %v", err)
		}

		reloaded, err := auth.Load(authPath, time.Hour)
		if err != nil {
			t.Fatalf("reload Load() failed: %v", err)
		}
		if reloaded.IsInitialized() {
			t.Error("expected reloaded manager to be uninitialized after Reset")
		}
	})

	t.Run("succeeds when auth file does not exist", func(t *testing.T) {
		authPath := filepath.Join(t.TempDir(), "missing", ".auth")
		if err := auth.Reset(authPath); err != nil {
			t.Errorf("Reset() on missing file = %v, want nil", err)
		}
	})

	t.Run("returns error when path is empty", func(t *testing.T) {
		if err := auth.Reset(""); err == nil {
			t.Error(`Reset("") = nil, want error`)
		}
	})
}
