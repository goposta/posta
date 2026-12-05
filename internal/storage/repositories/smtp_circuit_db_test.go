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

package repositories_test

import (
	"testing"
	"time"

	"github.com/goposta/posta/internal/models"
	"github.com/goposta/posta/internal/storage/repositories"
)

func TestSMTPCircuitBreaker(t *testing.T) {
	tx := migratedDB(t)
	f := newFixture(t, tx, "smtpcircuit")
	repo := repositories.NewSMTPRepository(tx)

	server := &models.SMTPServer{UserID: f.user, WorkspaceID: &f.ws, Host: "smtp.test.local", Port: 25, Status: models.SMTPStatusEnabled}
	if err := tx.Create(server).Error; err != nil {
		t.Fatalf("create: %v", err)
	}
	reload := func() *models.SMTPServer {
		got, err := repo.FindByID(server.ID)
		if err != nil {
			t.Fatalf("reload: %v", err)
		}
		return got
	}

	for i := 1; i <= 2; i++ {
		if err := repo.RecordFailure(server.ID, "dial failed", 3, time.Minute); err != nil {
			t.Fatalf("record failure: %v", err)
		}
	}
	got := reload()
	if got.ConsecutiveFailures != 2 || got.CircuitOpen(time.Now()) || got.LastFailureError != "dial failed" {
		t.Fatalf("after 2 faults: failures=%d open=%v err=%q", got.ConsecutiveFailures, got.CircuitOpen(time.Now()), got.LastFailureError)
	}

	if err := repo.RecordFailure(server.ID, "dial failed", 3, time.Minute); err != nil {
		t.Fatalf("record failure: %v", err)
	}
	got = reload()
	if !got.CircuitOpen(time.Now()) || got.CircuitOpen(time.Now().Add(2*time.Minute)) {
		t.Fatalf("after 3 faults the circuit should be open for one minute, until=%v", got.CircuitOpenUntil)
	}

	if err := repo.RecordSuccess(server.ID); err != nil {
		t.Fatalf("record success: %v", err)
	}
	got = reload()
	if got.ConsecutiveFailures != 0 || got.CircuitOpenUntil != nil {
		t.Fatalf("after success: failures=%d until=%v", got.ConsecutiveFailures, got.CircuitOpenUntil)
	}
}

func TestSMTPServerStatsCounters(t *testing.T) {
	tx := migratedDB(t)
	f := newFixture(t, tx, "smtpstats")
	other := newFixture(t, tx, "smtpstatsother")
	repo := repositories.NewSMTPRepository(tx)

	mk := func(ws uint, user uint) *models.SMTPServer {
		s := &models.SMTPServer{UserID: user, WorkspaceID: &ws, Host: "smtp.test.local", Port: 25, Status: models.SMTPStatusEnabled}
		if err := tx.Create(s).Error; err != nil {
			t.Fatalf("create: %v", err)
		}
		return s
	}
	busy, idle, foreign := mk(f.ws, f.user), mk(f.ws, f.user), mk(other.ws, other.user)

	for _, o := range []string{
		repositories.SMTPOutcomeSent, repositories.SMTPOutcomeSent, repositories.SMTPOutcomeSent,
		repositories.SMTPOutcomeRejected, repositories.SMTPOutcomeFault,
	} {
		if err := repo.RecordOutcome(busy.ID, o); err != nil {
			t.Fatalf("record %s: %v", o, err)
		}
	}
	if err := repo.RecordOutcome(foreign.ID, repositories.SMTPOutcomeSent); err != nil {
		t.Fatalf("record foreign: %v", err)
	}
	if err := repo.RecordOutcome(busy.ID, "status"); err == nil {
		t.Fatal("an unknown outcome must be refused")
	}

	now := time.Now()
	stats, err := repo.Stats(busy.ID, now.AddDate(0, 0, -6), now)
	if err != nil {
		t.Fatalf("stats: %v", err)
	}
	if stats.Sent != 3 || stats.Rejected != 1 || stats.Faults != 1 || len(stats.Daily) != 7 || stats.LastSentAt == nil {
		t.Fatalf("stats = %+v", stats.SMTPServerTotals)
	}

	ws := f.ws
	totals, err := repo.StatsByScope(repositories.ResourceScope{UserID: f.user, WorkspaceID: &ws}, now.AddDate(0, 0, -29), now)
	if err != nil {
		t.Fatalf("summary: %v", err)
	}
	if len(totals) != 2 || totals[0].SMTPServerID != busy.ID || totals[0].Sent != 3 || totals[1].SMTPServerID != idle.ID || totals[1].Sent != 0 ||
		len(totals[0].Daily) != 30 || totals[0].Daily[29].Sent != 3 {
		t.Fatalf("summary = %+v, want busy with 3 sent today and idle with none, and no foreign server", totals)
	}

	sent := &models.Email{UserID: f.user, WorkspaceID: &f.ws, Sender: "a@test.local", Recipients: []string{"b@test.local"},
		Subject: "s", SMTPHostname: busy.Host, SMTPServerID: &busy.ID}
	if err := tx.Create(sent).Error; err != nil {
		t.Fatalf("create email: %v", err)
	}

	if err := repo.Delete(busy.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	var kept models.Email
	tx.First(&kept, sent.ID)
	if kept.SMTPServerID != nil || kept.SMTPHostname != busy.Host {
		t.Fatalf("email after deleting its server: server_id=%v host=%q, want nil and the hostname kept", kept.SMTPServerID, kept.SMTPHostname)
	}
	var left int64
	tx.Model(&models.SMTPServerDailyStat{}).Where("smtp_server_id = ?", busy.ID).Count(&left)
	if left != 0 {
		t.Fatalf("%d stat rows left after deleting the server", left)
	}
}
