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
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/goposta/posta/internal/config"
	"github.com/goposta/posta/internal/models"
	"github.com/jkaninda/okapi"
	"gorm.io/gorm"
)

type fakeUsers map[uint]*models.User

func (f fakeUsers) FindByID(id uint) (*models.User, error) {
	if u, ok := f[id]; ok {
		return u, nil
	}
	return nil, gorm.ErrRecordNotFound
}

type userFunc func() (*models.User, error)

func (f userFunc) FindByID(uint) (*models.User, error) { return f() }

func TestSessionFollowsTheStoredUser(t *testing.T) {
	soon := time.Now().Add(time.Hour)
	const (
		me     = "GET /api/v1/users/me"
		cancel = "POST /api/v1/users/me/cancel-deletion"
		other  = "GET /api/v1/other"
		admin  = "GET /api/v1/admin/x"
	)
	found := func(u models.User) userFunc { return func() (*models.User, error) { return &u, nil } }
	failing := func(err error) userFunc { return func() (*models.User, error) { return nil, err } }

	for name, tc := range map[string]struct {
		users userFunc
		want  map[string]int
	}{
		"admin":    {found(models.User{Active: true, Role: models.UserRoleAdmin}), map[string]int{me: 200, other: 200, admin: 200}},
		"demoted":  {found(models.User{Active: true, Role: models.UserRoleUser}), map[string]int{me: 200, other: 200, admin: 403}},
		"disabled": {found(models.User{Role: models.UserRoleAdmin}), map[string]int{me: 403, cancel: 403, other: 403, admin: 403}},
		"scheduled for deletion": {found(models.User{Role: models.UserRoleAdmin, ScheduledDeletionAt: &soon}),
			map[string]int{me: 200, cancel: 200, other: 403, admin: 403}},
		"deleted":       {failing(gorm.ErrRecordNotFound), map[string]int{me: 401, other: 401, admin: 401}},
		"database down": {failing(errors.New("connection refused")), map[string]int{me: 503, admin: 503}},
	} {
		cfg := &config.Config{JWTSecret: testSecret}
		o := okapi.NewTestServer(t)
		pass := func(c *okapi.Context) error { return c.String(http.StatusOK, "ok") }
		session, adminAuth := JWTAuth(cfg, tc.users), JWTAdminAuth(cfg, tc.users)
		o.Get("/api/v1/users/me", pass).Use(session.Middleware)
		o.Post("/api/v1/users/me/cancel-deletion", pass).Use(session.Middleware)
		o.Get("/api/v1/other", pass).Use(session.Middleware)
		o.Get("/api/v1/admin/x", pass).Use(adminAuth.Middleware)
		for route, want := range tc.want {
			method, path := http.MethodGet, route[len("GET "):]
			if route == cancel {
				method, path = http.MethodPost, route[len("POST "):]
			}
			req := httptest.NewRequest(method, path, nil)
			req.Header.Set("Authorization", "Bearer "+testJWT(t, "admin"))
			rec := httptest.NewRecorder()
			o.ServeHTTP(rec, req)
			if rec.Code != want {
				t.Errorf("%s: %s = %d, want %d", name, route, rec.Code, want)
			}
		}
	}
}

func TestAdminStreamEndsWithTheRole(t *testing.T) {
	var demoted atomic.Bool
	users := userFunc(func() (*models.User, error) {
		if demoted.Load() {
			return &models.User{Active: true, Role: models.UserRoleUser}, nil
		}
		return &models.User{Active: true, Role: models.UserRoleAdmin}, nil
	})
	o := okapi.NewTestServer(t)
	started, ended := make(chan struct{}), make(chan struct{})
	o.Get("/stream", func(c *okapi.Context) error {
		close(started)
		<-c.Request().Context().Done()
		close(ended)
		return nil
	}).Use(EndStreamWithAdminAccess(users, nil, 5*time.Millisecond))

	go o.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/stream", nil))
	<-started
	select {
	case <-ended:
		t.Fatal("stream ended while the user was still an admin")
	case <-time.After(50 * time.Millisecond):
	}
	demoted.Store(true)
	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Fatal("stream outlived the admin role")
	}
}
