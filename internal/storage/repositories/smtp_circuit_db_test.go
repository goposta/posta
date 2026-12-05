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
