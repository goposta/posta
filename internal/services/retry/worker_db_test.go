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

package retry

import (
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/goposta/posta/internal/models"
	"github.com/goposta/posta/internal/storage/migration"
	"github.com/goposta/posta/internal/storage/repositories"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type recordingEnqueuer struct{ ids []uint }

func (r *recordingEnqueuer) EnqueueEmailResend(id uint) error {
	r.ids = append(r.ids, id)
	return nil
}

func retryTestDB(t *testing.T) *gorm.DB {
	t.Helper()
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
	return tx
}

type retryFixture struct {
	t    *testing.T
	tx   *gorm.DB
	user uint
	ws   uint
}

func newRetryFixture(t *testing.T) retryFixture {
	tx := retryTestDB(t)
	tag := fmt.Sprint(time.Now().UnixNano())
	f := retryFixture{t: t, tx: tx}
	user := &models.User{Name: "retry", Email: "retry-" + tag + "@test.local", PasswordHash: "x"}
	f.create(user)
	ws := &models.Workspace{DisplayName: "retry", Name: "retry-" + tag, OwnerID: user.ID}
	f.create(ws)
	f.user, f.ws = user.ID, ws.ID
	return f
}

func (f retryFixture) create(v any) {
	f.t.Helper()
	if err := f.tx.Create(v).Error; err != nil {
		f.t.Fatalf("create %T: %v", v, err)
	}
}

// server points at a closed local port, so a synchronous retry fails fast with a connection fault.
func (f retryFixture) server(workspace *uint, maxRetries int, allowed ...string) {
	f.create(&models.SMTPServer{UserID: f.user, WorkspaceID: workspace, Host: "127.0.0.1", Port: 1, MaxRetries: maxRetries, AllowedEmails: allowed, Status: models.SMTPStatusEnabled})
}

func (f retryFixture) failedEmail(workspace *uint, sender string, retries int) *models.Email {
	em := &models.Email{UserID: f.user, WorkspaceID: workspace, Sender: sender, Recipients: []string{"b@test.local"}, Subject: "s", Status: models.EmailStatusFailed, RetryCount: retries}
	f.create(em)
	return em
}

func (f retryFixture) run(enq Enqueuer) {
	w := NewWorker(repositories.NewEmailRepository(f.tx), repositories.NewSMTPRepository(f.tx), nil, time.Minute)
	if enq != nil {
		w.SetEnqueuer(enq)
	}
	w.processRetries()
}

func (f retryFixture) enqueued(enq *recordingEnqueuer, id uint) int {
	n := 0
	for _, got := range enq.ids {
		if got == id {
			n++
		}
	}
	return n
}

func TestProcessRetriesOneAttemptPerTick(t *testing.T) {
	f := newRetryFixture(t)
	f.server(&f.ws, 3)
	f.server(&f.ws, 3)
	em := f.failedEmail(&f.ws, "a@test.local", 0)

	f.run(nil)

	var got models.Email
	f.tx.First(&got, em.ID)
	if got.RetryCount != 1 {
		t.Fatalf("retry_count after one tick = %d, want 1: each server of the workspace retried it", got.RetryCount)
	}
}

func TestProcessRetriesUsesTheSendersServerLimit(t *testing.T) {
	f := newRetryFixture(t)
	f.server(&f.ws, 1, "billing@test.local")
	f.server(&f.ws, 5)
	billing := f.failedEmail(&f.ws, "billing@test.local", 1)
	other := f.failedEmail(&f.ws, "info@test.local", 1)

	enq := &recordingEnqueuer{}
	f.run(enq)

	if n := f.enqueued(enq, billing.ID); n != 0 {
		t.Errorf("billing email enqueued %d times, but its server allows 1 retry and it has used it", n)
	}
	if n := f.enqueued(enq, other.ID); n != 1 {
		t.Errorf("other email enqueued %d times, want once under the catch-all's limit of 5", n)
	}
}

func TestProcessRetriesKeepsAccountServersOutOfWorkspaces(t *testing.T) {
	f := newRetryFixture(t)
	f.server(&f.ws, 0)
	f.server(nil, 3)
	inWorkspace := f.failedEmail(&f.ws, "a@test.local", 0)
	accountLevel := f.failedEmail(nil, "a@test.local", 0)

	enq := &recordingEnqueuer{}
	f.run(enq)

	if n := f.enqueued(enq, inWorkspace.ID); n != 0 {
		t.Errorf("workspace email enqueued %d times by the account-level server; the workspace has retries off", n)
	}
	if n := f.enqueued(enq, accountLevel.ID); n != 1 {
		t.Errorf("account-level email enqueued %d times, want once", n)
	}
}
