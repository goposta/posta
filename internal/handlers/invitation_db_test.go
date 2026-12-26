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

package handlers

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/goposta/posta/internal/models"
	"github.com/goposta/posta/internal/storage/migration"
	"github.com/goposta/posta/internal/storage/repositories"
	"github.com/jkaninda/okapi"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestInvitationsNeedAProvenEmailOrTheToken(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_DSN")
	if dsn == "" {
		t.Skip("TEST_DATABASE_DSN not set")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Skipf("no test database: %v", err)
	}
	if err := migration.Run(db); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	tx := db.Begin()
	t.Cleanup(func() { tx.Rollback() })
	create := func(row any) {
		t.Helper()
		if err := tx.Create(row).Error; err != nil {
			t.Fatalf("create %T: %v", row, err)
		}
	}

	h := NewWorkspaceHandler(repositories.NewWorkspaceRepository(tx), repositories.NewUserRepository(tx), tx)
	var actor int
	o := okapi.NewTestServer(t)
	g := o.Group("/inv", func(c *okapi.Context) error {
		c.Set("user_id", actor)
		return c.Next()
	})
	g.Get("", h.MyInvitations)
	g.Post("/accept", okapi.H(h.AcceptInvitation))
	g.Post("/{id}/accept", okapi.H(h.AcceptInvitationByID))
	g.Post("/{id}/decline", okapi.H(h.DeclineInvitationByID))
	status := func(method, path, body string) int {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		o.ServeHTTP(rec, req)
		return rec.Code
	}

	owner := &models.User{Name: "o", Email: "owner@invite.test", PasswordHash: "x"}
	create(owner)
	now := time.Now()
	for _, unproven := range []bool{true, false} {
		tag := fmt.Sprintf("invitee-%v", unproven)
		ws := &models.Workspace{Name: tag, DisplayName: tag, OwnerID: owner.ID}
		create(ws)
		user := &models.User{Name: "i", Email: tag + "@invite.test", PasswordHash: "x", EmailVerifiedAt: &now, EmailUnproven: unproven}
		create(user)
		actor = int(user.ID)
		invite := func(n int) *models.WorkspaceInvitation {
			inv := &models.WorkspaceInvitation{
				WorkspaceID: ws.ID, Email: user.Email, Role: models.WorkspaceRoleAdmin, Token: fmt.Sprintf("%s-%d", tag, n),
				Status: models.InvitationStatusPending, InvitedBy: owner.ID, ExpiresAt: now.Add(time.Hour),
			}
			create(inv)
			return inv
		}
		members := func() (n int64) {
			tx.Model(&models.WorkspaceMember{}).Where("workspace_id = ? AND user_id = ?", ws.ID, user.ID).Count(&n)
			return n
		}
		want := http.StatusOK
		if unproven {
			want = http.StatusForbidden
		}
		first, second := invite(1), invite(2)
		if got := status(http.MethodGet, "/inv", ""); got != want {
			t.Errorf("unproven %v: list = %d, want %d", unproven, got, want)
		}
		if got := status(http.MethodPost, fmt.Sprintf("/inv/%d/decline", first.ID), ""); got != want {
			t.Errorf("unproven %v: decline = %d, want %d", unproven, got, want)
		}
		if got := status(http.MethodPost, fmt.Sprintf("/inv/%d/accept", second.ID), ""); got != want {
			t.Errorf("unproven %v: accept = %d, want %d", unproven, got, want)
		}
		if unproven {
			if members() != 0 {
				t.Fatal("an unproven user joined by ID")
			}
			if got := status(http.MethodPost, "/inv/accept", `{"token":"`+second.Token+`"}`); got != http.StatusOK {
				t.Errorf("accept by token = %d, want 200", got)
			}
		}
		if members() != 1 {
			t.Errorf("unproven %v: not a member after accepting", unproven)
		}
	}
}
