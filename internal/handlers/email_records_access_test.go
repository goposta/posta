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

func TestViewersCannotChangeEmailRecords(t *testing.T) {
	o := okapi.NewTestServer(t)
	g := o.Group("/t", func(c *okapi.Context) error {
		c.Set("user_id", 1)
		c.Set("workspace_id", 1)
		c.Set("workspace_role", string(models.WorkspaceRoleViewer))
		return c.Next()
	})
	inbound, emails, bounces := &InboundHandler{}, &EmailHandler{}, &BounceHandler{}
	g.Delete("/inbound/{id}", okapi.H(inbound.Delete))
	g.Post("/inbound/{id}/retry", okapi.H(inbound.Retry))
	g.Post("/emails/{id}/retry", okapi.H(emails.Retry))
	g.Post("/bounces", okapi.H(bounces.Record))

	const id = "550e8400-e29b-41d4-a716-446655440000"
	for _, tt := range []struct{ method, path, body, want string }{
		{http.MethodDelete, "/t/inbound/" + id, "", "Insufficient workspace permissions"},
		{http.MethodPost, "/t/inbound/" + id + "/retry", "", "Insufficient workspace permissions"},
		{http.MethodPost, "/t/emails/" + id + "/retry", "", "Insufficient workspace permissions"},
		{http.MethodPost, "/t/bounces", `{"email_id":"` + id + `","recipient":"a@b.test","type":"hard"}`, "insufficient workspace permissions"},
	} {
		req := httptest.NewRequest(tt.method, tt.path, strings.NewReader(tt.body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		o.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), tt.want) {
			t.Errorf("%s %s as viewer = %d %s, want 403", tt.method, tt.path, rec.Code, rec.Body)
		}
	}
}

func TestEmailRecordsStayInTheirWorkspace(t *testing.T) {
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

	user := &models.User{Name: "o", Email: "owner@records.test", PasswordHash: "x"}
	create(user)
	var workspaces [2]*models.Workspace
	var sent [2]*models.Email
	for i := range workspaces {
		name := fmt.Sprintf("records-%d", i)
		workspaces[i] = &models.Workspace{Name: name, DisplayName: name, OwnerID: user.ID}
		create(workspaces[i])
		sent[i] = &models.Email{UserID: user.ID, WorkspaceID: &workspaces[i].ID, Sender: "a@records.test", Recipients: []string{"b@records.test"}, Subject: "x", Status: models.EmailStatusSent}
		create(sent[i])
	}
	domain := &models.Domain{UserID: user.ID, WorkspaceID: &workspaces[0].ID, Domain: "records.test", VerificationToken: "x"}
	create(domain)
	mail := &models.InboundEmail{DomainID: domain.ID, UserID: user.ID, WorkspaceID: &workspaces[0].ID, Sender: "a@records.test", Recipients: []string{"b@records.test"}, Source: "smtp", ReceivedAt: time.Now()}
	create(mail)

	bounces := NewBounceHandler(repositories.NewBounceRepository(tx), repositories.NewSuppressionRepository(tx), repositories.NewEmailRepository(tx), nil)
	inbound := &InboundHandler{repo: repositories.NewInboundEmailRepository(tx)}
	o := okapi.NewTestServer(t)
	g := o.Group("/t", func(c *okapi.Context) error {
		c.Set("user_id", int(user.ID))
		c.Set("workspace_id", int(workspaces[0].ID))
		c.Set("workspace_role", string(models.WorkspaceRoleEditor))
		return c.Next()
	})
	g.Post("/bounces", okapi.H(bounces.Record))
	g.Delete("/inbound/{id}", okapi.H(inbound.Delete))
	status := func(method, path, body string) int {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		o.ServeHTTP(rec, req)
		return rec.Code
	}
	count := func(model any) (n int64) {
		tx.Model(model).Where("workspace_id IN ?", []uint{workspaces[0].ID, workspaces[1].ID}).Count(&n)
		return n
	}
	complaint := func(em *models.Email) string {
		return `{"email_id":"` + em.UUID + `","recipient":"b@records.test","type":"complaint"}`
	}

	if got := status(http.MethodPost, "/t/bounces", complaint(sent[1])); got != http.StatusNotFound {
		t.Errorf("bounce on another workspace's email = %d, want 404", got)
	}
	if b, s := count(&models.Bounce{}), count(&models.Suppression{}); b != 0 || s != 0 {
		t.Errorf("refused bounce left %d bounces and %d suppressions", b, s)
	}
	if got := status(http.MethodPost, "/t/bounces", complaint(sent[0])); got != http.StatusCreated {
		t.Errorf("bounce on own email = %d, want 201", got)
	}
	if got := status(http.MethodDelete, "/t/inbound/"+mail.UUID, ""); got != http.StatusNoContent {
		t.Errorf("editor deleting inbound mail = %d, want 204", got)
	}
}
