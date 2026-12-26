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

package smtprelay

import (
	"errors"
	"fmt"
	"net"
	"net/smtp"
	"net/textproto"
	"os"
	"testing"
	"time"

	"github.com/goposta/posta/internal/models"
	"github.com/goposta/posta/internal/services/email"
	"github.com/goposta/posta/internal/storage/migration"
	"github.com/goposta/posta/internal/storage/repositories"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type brokenMembers struct{}

func (brokenMembers) FindMember(uint, uint) (*models.WorkspaceMember, error) {
	return nil, errors.New("connection refused")
}

func smtpCode(err error) int {
	var reply *textproto.Error
	if errors.As(err, &reply) {
		return reply.Code
	}
	return 0
}

func TestRelayCredentialFollowsItsCreatorsAccess(t *testing.T) {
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
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}

	tag := fmt.Sprintf("relay-%d", time.Now().UnixNano())
	owner := &models.User{Name: "o", Email: tag + "-owner@relay.test", PasswordHash: "x", Active: true}
	editor := &models.User{Name: "e", Email: tag + "-editor@relay.test", PasswordHash: "x", Active: true}
	must(db.Create(owner).Error)
	must(db.Create(editor).Error)
	ws := &models.Workspace{Name: tag, DisplayName: tag, OwnerID: owner.ID}
	must(db.Create(ws).Error)
	t.Cleanup(func() {
		db.Where("workspace_id = ?", ws.ID).Delete(&models.SMTPCredential{})
		db.Where("workspace_id = ?", ws.ID).Delete(&models.WorkspaceMember{})
		db.Delete(ws)
		db.Delete(owner)
		db.Delete(editor)
	})

	users, workspaces, creds := repositories.NewUserRepository(db), repositories.NewWorkspaceRepository(db), repositories.NewSMTPCredentialRepository(db)
	join := func() {
		t.Helper()
		must(workspaces.AddMember(&models.WorkspaceMember{WorkspaceID: ws.ID, UserID: editor.ID, Role: models.WorkspaceRoleEditor}))
	}
	join()

	serve := func(b *Backend) string {
		srv, err := NewSMTPServer(b, SMTPConfig{Host: "127.0.0.1", Hostname: "localhost"})
		must(err)
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		must(err)
		t.Cleanup(func() { _ = srv.Close() })
		go func() { _ = srv.Serve(ln) }()
		return ln.Addr().String()
	}
	addr := serve(NewBackend(creds, users, workspaces, &email.Service{}, 1024))
	username, password, cred, err := NewCredentialService(creds).GenerateCredential(editor.ID, ws.ID, "app", nil)
	must(err)

	signIn := func(addr string) (*smtp.Client, int) {
		t.Helper()
		client, err := smtp.Dial(addr)
		must(err)
		t.Cleanup(func() { _ = client.Close() })
		return client, smtpCode(client.Auth(smtp.PlainAuth("", username, password, "127.0.0.1")))
	}
	// An empty MAIL FROM is refused by the email service with 451, which shows that the message got past the access check.
	const reachedService = 451
	send := func(client *smtp.Client) int {
		t.Helper()
		must(client.Mail(""))
		must(client.Rcpt("to@relay.test"))
		w, err := client.Data()
		must(err)
		_, err = fmt.Fprint(w, "Subject: x\r\n\r\nhi\r\n")
		must(err)
		return smtpCode(w.Close())
	}

	steps := []struct {
		name       string
		lose, back func()
	}{
		{"removed", func() { must(workspaces.RemoveMember(ws.ID, editor.ID)) }, join},
		{"made a viewer",
			func() { must(workspaces.UpdateMemberRole(ws.ID, editor.ID, models.WorkspaceRoleViewer)) },
			func() { must(workspaces.UpdateMemberRole(ws.ID, editor.ID, models.WorkspaceRoleEditor)) }},
		{"disabled",
			func() { must(db.Model(editor).Update("active", false).Error) },
			func() { must(db.Model(editor).Update("active", true).Error) }},
		{"revoked",
			func() { must(creds.Revoke(cred.ID)) },
			func() { must(db.Model(cred).Update("revoked", false).Error) }},
	}
	for _, step := range steps {
		open, code := signIn(addr)
		if code != 0 {
			t.Fatalf("before %s: AUTH = %d, want success", step.name, code)
		}
		if got := send(open); got != reachedService {
			t.Fatalf("before %s: message = %d, want %d", step.name, got, reachedService)
		}
		step.lose()
		if got := send(open); got != 550 {
			t.Errorf("%s: message on an open connection = %d, want 550", step.name, got)
		}
		if _, code := signIn(addr); code != 535 {
			t.Errorf("%s: AUTH = %d, want 535", step.name, code)
		}
		step.back()
	}

	broken := serve(NewBackend(creds, users, brokenMembers{}, &email.Service{}, 1024))
	if _, code := signIn(broken); code != 454 {
		t.Errorf("database fault: AUTH = %d, want 454", code)
	}
}
