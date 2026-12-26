// Copyright (c) 2026 Jonas Kaninda.
//
// This file is part of Posta.
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU Affero General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
// GNU Affero General Public License for more details.
//
// You should have received a copy of the GNU Affero General Public License
// along with this program.  If not, see <https://www.gnu.org/licenses/>.
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package middlewares

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/goposta/posta/internal/config"
	"github.com/goposta/posta/internal/models"
	"github.com/jkaninda/okapi"
)

const testSecret = "test-secret-value"

func testJWT(t *testing.T, role string) string {
	t.Helper()
	tok, err := okapi.GenerateJwtToken([]byte(testSecret), map[string]any{
		"sub":   1,
		"email": "u@example.com",
		"role":  role,
		"aud":   "posta",
		"jti":   "jti-1",
	}, time.Hour)
	if err != nil {
		t.Fatalf("GenerateJwtToken: %v", err)
	}
	return tok
}

// Nil API-key collaborators are safe: a non-psk_ credential reaching the key path would panic, not pass.
func jwtOnlyServer(t *testing.T) *okapi.TestServer {
	t.Helper()
	cfg := &config.Config{JWTSecret: testSecret}
	o := okapi.NewTestServer(t)
	o.Get("/protected", func(c *okapi.Context) error {
		return c.String(http.StatusOK, c.GetString(CtxAuthMethod))
	}).Use(Authenticate(JWTAuth(cfg, fakeUsers{1: {ID: 1, Active: true}}), nil, nil, nil, nil))
	return o
}

func TestAuthenticate_JWT(t *testing.T) {
	token := testJWT(t, "user")

	cases := []struct {
		name       string
		apply      func(*http.Request)
		wantStatus int
	}{
		{
			name:       "authorization header",
			apply:      func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+token) },
			wantStatus: http.StatusOK,
		},
		{
			name:       "session cookie",
			apply:      func(r *http.Request) { r.AddCookie(&http.Cookie{Name: SessionCookieName, Value: token}) },
			wantStatus: http.StatusOK,
		},
		{
			name:       "no credential",
			apply:      func(*http.Request) {},
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "garbage bearer token",
			apply:      func(r *http.Request) { r.Header.Set("Authorization", "Bearer not-a-jwt") },
			wantStatus: http.StatusUnauthorized,
		},
		{
			// A JWT in the URL must never authenticate, even when the token itself is valid.
			name:       "valid jwt in query is refused",
			apply:      func(r *http.Request) { r.URL.RawQuery = "token=" + token },
			wantStatus: http.StatusUnauthorized,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			o := jwtOnlyServer(t)
			req := httptest.NewRequest(http.MethodGet, "/protected", nil)
			tc.apply(req)
			rec := httptest.NewRecorder()
			o.ServeHTTP(rec, req)

			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d (body %s)", rec.Code, tc.wantStatus, rec.Body.String())
			}
			if tc.wantStatus == http.StatusOK && rec.Body.String() != AuthMethodJWT {
				t.Errorf("auth_method = %q, want %q", rec.Body.String(), AuthMethodJWT)
			}
		})
	}
}

// An expired or revoked cookie must be rejected as an invalid session, not fall through to "auth required".
func TestAuthenticate_RejectsExpiredCookie(t *testing.T) {
	expired, err := okapi.GenerateJwtToken([]byte(testSecret), map[string]any{
		"sub": 1, "aud": "posta", "jti": "jti-1",
	}, -time.Hour)
	if err != nil {
		t.Fatalf("GenerateJwtToken: %v", err)
	}

	o := jwtOnlyServer(t)
	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: expired})
	rec := httptest.NewRecorder()
	o.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", rec.Code)
	}
}

// No jti means no revocation check, so it must be a 401, not okapi's default 403 for a ValidateClaims failure.
func TestAuthenticate_RejectsTokenWithoutJTI(t *testing.T) {
	noJTI, err := okapi.GenerateJwtToken([]byte(testSecret), map[string]any{
		"sub": 1, "aud": "posta", "role": "user",
	}, time.Hour)
	if err != nil {
		t.Fatalf("GenerateJwtToken: %v", err)
	}

	o := jwtOnlyServer(t)
	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: noJTI})
	rec := httptest.NewRecorder()
	o.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", rec.Code)
	}
}

// The asserted panic proves a psk_ credential reached the API-key path instead of being parsed as a JWT.
func TestAuthenticate_RoutesAPIKeyPrefixToKeyPath(t *testing.T) {
	for _, tc := range []struct {
		name  string
		apply func(*http.Request)
	}{
		{"header", func(r *http.Request) { r.Header.Set("Authorization", "Bearer psk_deadbeef") }},
		{"bare header", func(r *http.Request) { r.Header.Set("Authorization", "psk_deadbeef") }},
		{"query", func(r *http.Request) { r.URL.RawQuery = "token=psk_deadbeef" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("psk_ credential did not reach the API-key path")
				}
			}()

			cfg := &config.Config{JWTSecret: testSecret}
			mw := Authenticate(JWTAuth(cfg, fakeUsers{1: {ID: 1, Active: true}}), nil, nil, nil, nil)
			req := httptest.NewRequest(http.MethodGet, "/protected", nil)
			tc.apply(req)

			o := okapi.NewTestServer(t)
			c := okapi.NewContext(o.Okapi, httptest.NewRecorder(), req)
			_ = mw(c)
		})
	}
}

// The stored role decides, whatever the token's own role claim says.
func TestJWTAdminAuth_RejectsNonAdmin(t *testing.T) {
	cfg := &config.Config{JWTSecret: testSecret}

	for _, tc := range []struct {
		role       string
		wantStatus int
	}{
		{"admin", http.StatusOK},
		{"user", http.StatusForbidden},
	} {
		t.Run(tc.role, func(t *testing.T) {
			adminAuth := JWTAdminAuth(cfg, fakeUsers{1: {ID: 1, Active: true, Role: models.UserRole(tc.role)}})
			o := okapi.NewTestServer(t)
			o.Get("/admin", func(c *okapi.Context) error {
				return c.String(http.StatusOK, "ok")
			}).Use(adminAuth.Middleware)

			req := httptest.NewRequest(http.MethodGet, "/admin", nil)
			req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: testJWT(t, "admin")})
			rec := httptest.NewRecorder()
			o.ServeHTTP(rec, req)

			if rec.Code != tc.wantStatus {
				t.Errorf("role %q: status = %d, want %d", tc.role, rec.Code, tc.wantStatus)
			}
		})
	}
}

// The lookup order is load-bearing: header for CLI/SDK, cookie for the browser, and no query source at all.
func TestTokenLookup(t *testing.T) {
	if want := "header:Authorization,cookie:posta_session"; tokenLookup != want {
		t.Errorf("tokenLookup = %q, want %q", tokenLookup, want)
	}
	if strings.Contains(tokenLookup, "query") {
		t.Error("a user JWT must never be accepted from the query string")
	}
}
