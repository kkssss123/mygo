package server_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kkssss123/mygo/internal/auth"
	"github.com/kkssss123/mygo/internal/server"
	"github.com/kkssss123/mygo/internal/testutil"
)

func newAuthTestServer(t *testing.T, ttl time.Duration) (http.Handler, string) {
	t.Helper()
	baseTime := time.Date(2026, 12, 12, 3, 0, 0, 0, time.Local)
	st, _ := testutil.SetupTestStorage(t, baseTime)

	authPath := filepath.Join(t.TempDir(), "mygo", ".auth")
	mgr, err := auth.Load(authPath, ttl)
	if err != nil {
		t.Fatalf("auth.Load() failed: %v", err)
	}
	return server.New(st, mgr, nil, false, nil).Handler(), authPath
}

func jsonReq(t *testing.T, method, target string, payload any) *http.Request {
	t.Helper()
	var body bytes.Buffer
	if payload != nil {
		if err := json.NewEncoder(&body).Encode(payload); err != nil {
			t.Fatalf("json.Encode() failed: %v", err)
		}
	}
	r := httptest.NewRequest(method, target, &body)
	r.Header.Set("Content-Type", "application/json")
	return r
}

func findSessionCookie(t *testing.T, rec *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, c := range rec.Result().Cookies() {
		if c.Name == "mygo_session" {
			return c
		}
	}
	return nil
}

func TestAuthPublicAndProtectedRoutes(t *testing.T) {
	handler, _ := newAuthTestServer(t, time.Hour)

	t.Run("public endpoints succeed without session cookie before setup", func(t *testing.T) {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/auth/status", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("status code = %d, want %d", rec.Code, http.StatusOK)
		}

		var status struct {
			Initialized   bool `json:"initialized"`
			Authenticated bool `json:"authenticated"`
		}
		if err := json.NewDecoder(rec.Body).Decode(&status); err != nil {
			t.Fatalf("decode status: %v", err)
		}
		if status.Initialized || status.Authenticated {
			t.Errorf("got %+v, want initialized=false, authenticated=false", status)
		}

		staticRec := httptest.NewRecorder()
		handler.ServeHTTP(staticRec, httptest.NewRequest(http.MethodGet, "/", nil))
		if staticRec.Code != http.StatusOK {
			t.Errorf("GET / code = %d, want %d", staticRec.Code, http.StatusOK)
		}
	})

	t.Run("login before setup returns 409 Conflict", func(t *testing.T) {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, jsonReq(t, http.MethodPost, "/api/login", map[string]string{
			"password": "password123",
		}))
		if rec.Code != http.StatusConflict {
			t.Errorf("POST /api/login before setup code = %d, want %d", rec.Code, http.StatusConflict)
		}
	})

	t.Run("protected endpoints return 401 when unauthenticated", func(t *testing.T) {
		protected := []struct {
			method string
			path   string
		}{
			{http.MethodGet, "/api/entries"},
			{http.MethodGet, "/api/files?path=README.md"},
			{http.MethodPost, "/api/download-zip"},
			{http.MethodPost, "/api/change-password"},
			{http.MethodPost, "/api/logout"},
		}

		for _, ep := range protected {
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, httptest.NewRequest(ep.method, ep.path, nil))
			if rec.Code != http.StatusUnauthorized {
				t.Errorf("%s %s code = %d, want %d", ep.method, ep.path, rec.Code, http.StatusUnauthorized)
			}
		}
	})
}

func TestAuthLifecycle(t *testing.T) {
	handler, authPath := newAuthTestServer(t, time.Hour)

	// 1. 약한 비밀번호(8자 미만) 차단
	weakRec := httptest.NewRecorder()
	handler.ServeHTTP(weakRec, jsonReq(t, http.MethodPost, "/api/setup", map[string]string{
		"password": "short",
	}))
	if weakRec.Code != http.StatusBadRequest {
		t.Fatalf("weak setup code = %d, want %d", weakRec.Code, http.StatusBadRequest)
	}

	// 2. 정상 초기 설정 -> 204 No Content & 세션 쿠키 발급
	setupRec := httptest.NewRecorder()
	handler.ServeHTTP(setupRec, jsonReq(t, http.MethodPost, "/api/setup", map[string]string{
		"password": "initial-password-123",
	}))
	if setupRec.Code != http.StatusNoContent {
		t.Fatalf("setup code = %d, want %d (body: %s)", setupRec.Code, http.StatusNoContent, setupRec.Body.String())
	}

	sessionCookie := findSessionCookie(t, setupRec)
	if sessionCookie == nil || sessionCookie.Value == "" {
		t.Fatal("expected mygo_session cookie on setup")
	}
	if !sessionCookie.HttpOnly || sessionCookie.SameSite != http.SameSiteLaxMode || sessionCookie.Path != "/" {
		t.Errorf("unexpected cookie attributes: %+v", sessionCookie)
	}
	if sessionCookie.Secure {
		t.Errorf("expected Secure=false on plain HTTP request")
	}

	// 3. 이미 초기화된 상태에서 재설정 시도 -> 409 Conflict
	reSetupRec := httptest.NewRecorder()
	handler.ServeHTTP(reSetupRec, jsonReq(t, http.MethodPost, "/api/setup", map[string]string{
		"password": "another-password-123",
	}))
	if reSetupRec.Code != http.StatusConflict {
		t.Errorf("duplicate setup code = %d, want %d", reSetupRec.Code, http.StatusConflict)
	}

	// 4. 발급받은 쿠키로 보호된 API 및 상태 확인 통과
	entriesReq := httptest.NewRequest(http.MethodGet, "/api/entries", nil)
	entriesReq.AddCookie(sessionCookie)
	entriesRec := httptest.NewRecorder()
	handler.ServeHTTP(entriesRec, entriesReq)
	if entriesRec.Code != http.StatusOK {
		t.Fatalf("authenticated GET /api/entries code = %d, want %d", entriesRec.Code, http.StatusOK)
	}

	statusReq := httptest.NewRequest(http.MethodGet, "/api/auth/status", nil)
	statusReq.AddCookie(sessionCookie)
	statusRec := httptest.NewRecorder()
	handler.ServeHTTP(statusRec, statusReq)
	var status struct {
		Initialized   bool `json:"initialized"`
		Authenticated bool `json:"authenticated"`
	}
	if err := json.NewDecoder(statusRec.Body).Decode(&status); err != nil {
		t.Fatalf("decode status: %v", err)
	}
	if !status.Initialized || !status.Authenticated {
		t.Errorf("got %+v, want initialized=true, authenticated=true", status)
	}

	// 5. 비밀번호 변경: 현재 비밀번호 틀림 -> 401
	badChangeReq := jsonReq(t, http.MethodPost, "/api/change-password", map[string]string{
		"current_password": "wrong-password",
		"new_password":     "updated-password-456",
	})
	badChangeReq.AddCookie(sessionCookie)
	badChangeRec := httptest.NewRecorder()
	handler.ServeHTTP(badChangeRec, badChangeReq)
	if badChangeRec.Code != http.StatusUnauthorized {
		t.Errorf("wrong current password code = %d, want %d", badChangeRec.Code, http.StatusUnauthorized)
	}

	// 6. 비밀번호 변경 성공 -> 새 쿠키 발급 + 기존 쿠키 즉시 무효화
	changeReq := jsonReq(t, http.MethodPost, "/api/change-password", map[string]string{
		"current_password": "initial-password-123",
		"new_password":     "updated-password-456",
	})
	changeReq.AddCookie(sessionCookie)
	changeRec := httptest.NewRecorder()
	handler.ServeHTTP(changeRec, changeReq)
	if changeRec.Code != http.StatusNoContent {
		t.Fatalf("change password code = %d, want %d", changeRec.Code, http.StatusNoContent)
	}

	newCookie := findSessionCookie(t, changeRec)
	if newCookie == nil || newCookie.Value == "" || newCookie.Value == sessionCookie.Value {
		t.Fatalf("expected rotated session cookie, got %+v", newCookie)
	}

	// 구 세션 쿠키 재사용 차단 검증
	staleReq := httptest.NewRequest(http.MethodGet, "/api/entries", nil)
	staleReq.AddCookie(sessionCookie)
	staleRec := httptest.NewRecorder()
	handler.ServeHTTP(staleRec, staleReq)
	if staleRec.Code != http.StatusUnauthorized {
		t.Errorf("stale session cookie code = %d, want %d", staleRec.Code, http.StatusUnauthorized)
	}

	// 7. 로그아웃 -> 쿠키 삭제 헤더 + 서버 세션 폐기
	logoutReq := httptest.NewRequest(http.MethodPost, "/api/logout", nil)
	logoutReq.AddCookie(newCookie)
	logoutRec := httptest.NewRecorder()
	handler.ServeHTTP(logoutRec, logoutReq)
	if logoutRec.Code != http.StatusNoContent {
		t.Fatalf("logout code = %d, want %d", logoutRec.Code, http.StatusNoContent)
	}

	clearedCookie := findSessionCookie(t, logoutRec)
	if clearedCookie == nil || clearedCookie.MaxAge >= 0 {
		t.Errorf("expected expired Set-Cookie header on logout, got %+v", clearedCookie)
	}

	afterLogoutReq := httptest.NewRequest(http.MethodGet, "/api/entries", nil)
	afterLogoutReq.AddCookie(newCookie)
	afterLogoutRec := httptest.NewRecorder()
	handler.ServeHTTP(afterLogoutRec, afterLogoutReq)
	if afterLogoutRec.Code != http.StatusUnauthorized {
		t.Errorf("revoked session cookie code = %d, want %d", afterLogoutRec.Code, http.StatusUnauthorized)
	}

	// 8. 재로그인 (구 비밀번호 거부, 새 비밀번호 통과 + HTTPS 프록시 Secure 플래그 확인)
	oldLoginRec := httptest.NewRecorder()
	handler.ServeHTTP(oldLoginRec, jsonReq(t, http.MethodPost, "/api/login", map[string]string{
		"password": "initial-password-123",
	}))
	if oldLoginRec.Code != http.StatusUnauthorized {
		t.Errorf("login with old password code = %d, want %d", oldLoginRec.Code, http.StatusUnauthorized)
	}

	httpsLoginReq := jsonReq(t, http.MethodPost, "/api/login", map[string]string{
		"password": "updated-password-456",
	})
	httpsLoginReq.Header.Set("X-Forwarded-Proto", "https")
	httpsLoginRec := httptest.NewRecorder()
	handler.ServeHTTP(httpsLoginRec, httpsLoginReq)
	if httpsLoginRec.Code != http.StatusNoContent {
		t.Fatalf("login with new password code = %d, want %d", httpsLoginRec.Code, http.StatusNoContent)
	}

	secureCookie := findSessionCookie(t, httpsLoginRec)
	if secureCookie == nil || !secureCookie.Secure {
		t.Errorf("expected Secure=true cookie when X-Forwarded-Proto is https, got %+v", secureCookie)
	}

	// 9. 서버 재시작 후 auth 파일 영속성 검증
	reloadedMgr, err := auth.Load(authPath, time.Hour)
	if err != nil {
		t.Fatalf("reload auth.Load() failed: %v", err)
	}
	if !reloadedMgr.IsInitialized() {
		t.Error("expected reloaded auth manager to remain initialized")
	}
	if err := reloadedMgr.Verify("updated-password-456"); err != nil {
		t.Errorf("Verify() on reloaded manager failed: %v", err)
	}
}

func TestAuthSessionExpirationAndMalformedInput(t *testing.T) {
	t.Run("expired session cookie is rejected", func(t *testing.T) {
		handler, _ := newAuthTestServer(t, 20*time.Millisecond)

		setupRec := httptest.NewRecorder()
		handler.ServeHTTP(setupRec, jsonReq(t, http.MethodPost, "/api/setup", map[string]string{
			"password": "password-1234",
		}))
		cookie := findSessionCookie(t, setupRec)
		if cookie == nil {
			t.Fatal("missing session cookie")
		}

		time.Sleep(30 * time.Millisecond)

		req := httptest.NewRequest(http.MethodGet, "/api/entries", nil)
		req.AddCookie(cookie)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("expired session code = %d, want %d", rec.Code, http.StatusUnauthorized)
		}
	})

	t.Run("rejects malformed JSON and oversized body", func(t *testing.T) {
		handler, _ := newAuthTestServer(t, time.Hour)

		badJSON := httptest.NewRequest(http.MethodPost, "/api/setup", strings.NewReader("{bad"))
		rec1 := httptest.NewRecorder()
		handler.ServeHTTP(rec1, badJSON)
		if rec1.Code != http.StatusBadRequest {
			t.Errorf("malformed JSON code = %d, want %d", rec1.Code, http.StatusBadRequest)
		}

		oversized := jsonReq(t, http.MethodPost, "/api/setup", map[string]string{
			"password": strings.Repeat("a", 5000),
		})
		rec2 := httptest.NewRecorder()
		handler.ServeHTTP(rec2, oversized)
		if rec2.Code != http.StatusBadRequest {
			t.Errorf("oversized body code = %d, want %d", rec2.Code, http.StatusBadRequest)
		}
	})
}
