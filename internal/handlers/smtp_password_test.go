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
	"bufio"
	"encoding/base64"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/goposta/posta/internal/models"
	"github.com/goposta/posta/internal/services/audit"
	"github.com/goposta/posta/internal/services/eventbus"
	"github.com/goposta/posta/internal/storage/migration"
	"github.com/goposta/posta/internal/storage/repositories"
	"github.com/jkaninda/okapi"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type captureSMTP struct {
	port int
	mu   sync.Mutex
	auth []string
}

func (s *captureSMTP) seen() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return strings.Join(s.auth, ",")
}

func newCaptureSMTP(t *testing.T) *captureSMTP {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	s := &captureSMTP{port: ln.Addr().(*net.TCPAddr).Port}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go s.serve(conn)
		}
	}()
	return s
}

func (s *captureSMTP) serve(conn net.Conn) {
	defer func() { _ = conn.Close() }()
	_, _ = fmt.Fprint(conn, "220 capture\r\n")
	lines := bufio.NewScanner(conn)
	for lines.Scan() {
		line := lines.Text()
		switch {
		case strings.HasPrefix(line, "EHLO"):
			_, _ = fmt.Fprint(conn, "250-capture\r\n250 AUTH PLAIN\r\n")
		case strings.HasPrefix(line, "AUTH PLAIN "):
			raw, _ := base64.StdEncoding.DecodeString(strings.TrimPrefix(line, "AUTH PLAIN "))
			s.mu.Lock()
			s.auth = append(s.auth, strings.Trim(strings.ReplaceAll(string(raw), "\x00", ":"), ":"))
			s.mu.Unlock()
			_, _ = fmt.Fprint(conn, "235 ok\r\n")
		case line == "QUIT":
			_, _ = fmt.Fprint(conn, "221 bye\r\n")
			return
		default:
			_, _ = fmt.Fprint(conn, "250 ok\r\n")
		}
	}
}

func TestStoredSMTPPasswordStaysWithItsServer(t *testing.T) {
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

	owner := &models.User{Name: "o", Email: "owner@smtp.test", PasswordHash: "x"}
	create(owner)
	ws := &models.Workspace{Name: "smtp-pw", DisplayName: "smtp-pw", OwnerID: owner.ID}
	create(ws)

	log := audit.NewLogger(eventbus.New(repositories.NewEventRepository(tx)))
	smtpRepo, serverRepo := repositories.NewSMTPRepository(tx), repositories.NewServerRepository(tx)
	workspaceServers := NewSMTPHandler(smtpRepo, repositories.NewDomainRepository(tx), log)
	sharedServers := NewServerHandler(serverRepo, log)
	o := okapi.NewTestServer(t)
	g := o.Group("/t", func(c *okapi.Context) error {
		c.Set("user_id", int(owner.ID))
		c.Set("workspace_id", int(ws.ID))
		c.Set("workspace_role", string(models.WorkspaceRoleEditor))
		return c.Next()
	})
	g.Put("/workspace/{id}", okapi.H(workspaceServers.Update))
	g.Put("/shared/{id}", okapi.H(sharedServers.Update))

	for _, kind := range []string{"workspace", "shared"} {
		t.Run(kind, func(t *testing.T) {
			home, other := newCaptureSMTP(t), newCaptureSMTP(t)
			var id uint
			add := func(username, password string) {
				if kind == "workspace" {
					s := &models.SMTPServer{UserID: owner.ID, WorkspaceID: &ws.ID, Host: "127.0.0.1", Port: home.port, Username: username, Password: password, Encryption: models.EncryptionNone, Weight: 1, Status: models.SMTPStatusEnabled}
					create(s)
					id = s.ID
					return
				}
				s := &models.Server{Name: "s", Host: "127.0.0.1", Port: home.port, Username: username, Password: password, Encryption: models.EncryptionNone, Status: models.SMTPStatusEnabled}
				create(s)
				id = s.ID
			}
			stored := func() (string, int, string) {
				if kind == "workspace" {
					s, err := smtpRepo.FindByID(id)
					if err != nil {
						t.Fatal(err)
					}
					return s.Host, s.Port, s.Password
				}
				s, err := serverRepo.FindByID(id)
				if err != nil {
					t.Fatal(err)
				}
				return s.Host, s.Port, s.Password
			}
			put := func(body string) int {
				req := httptest.NewRequest(http.MethodPut, fmt.Sprintf("/t/%s/%d", kind, id), strings.NewReader(body))
				req.Header.Set("Content-Type", "application/json")
				rec := httptest.NewRecorder()
				o.ServeHTTP(rec, req)
				return rec.Code
			}

			add("relay", "owner-secret")
			for _, body := range []string{
				fmt.Sprintf(`{"port":%d}`, other.port),
				fmt.Sprintf(`{"port":%d,"status":"enabled"}`, other.port),
				fmt.Sprintf(`{"port":%d,"status":"disabled"}`, other.port),
				`{"host":"localhost"}`,
				`{"encryption":"starttls"}`,
			} {
				if got := put(body); got != http.StatusBadRequest {
					t.Errorf("%s without a password = %d, want 400", body, got)
				}
				if host, port, password := stored(); host != "127.0.0.1" || port != home.port || password != "owner-secret" {
					t.Fatalf("%s was saved: %s:%d", body, host, port)
				}
			}
			if got := home.seen() + other.seen(); got != "" {
				t.Fatalf("a refused update still signed in: %s", got)
			}

			if got := put(fmt.Sprintf(`{"host":"127.0.0.1","port":%d,"encryption":"none","password":"","max_retries":2}`, home.port)); got != http.StatusOK {
				t.Errorf("same target without a password = %d, want 200", got)
			}
			if got := put(fmt.Sprintf(`{"port":%d,"password":"new-secret"}`, other.port)); got != http.StatusOK {
				t.Errorf("new target with a password = %d, want 200", got)
			}
			if got := other.seen(); got != "relay:new-secret" {
				t.Errorf("new target got %q, want only the new password", got)
			}

			add("", "")
			if got := put(fmt.Sprintf(`{"port":%d}`, other.port)); got != http.StatusOK {
				t.Errorf("server without a password = %d, want 200", got)
			}
		})
	}
}
