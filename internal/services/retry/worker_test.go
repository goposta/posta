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
	"testing"
	"time"

	"github.com/goposta/posta/internal/models"
)

func ws(id uint) *uint { return &id }

func server(id, user uint, workspace *uint, maxRetries int, allowed ...string) models.SMTPServer {
	return models.SMTPServer{ID: id, UserID: user, WorkspaceID: workspace, MaxRetries: maxRetries, AllowedEmails: allowed, Status: models.SMTPStatusEnabled}
}

func TestRetryScopesVisitsEachScopeOnce(t *testing.T) {
	scopes := retryScopes([]models.SMTPServer{
		server(1, 10, ws(5), 2),
		server(2, 11, ws(5), 4),
		server(3, 10, ws(6), 1),
		server(4, 10, nil, 3),
		server(5, 10, nil, 1),
	})
	if len(scopes) != 3 {
		t.Fatalf("scopes = %+v, want workspace 5, workspace 6 and user 10's account servers", scopes)
	}
	if *scopes[0].WorkspaceID != 5 || scopes[0].MaxRetries != 4 {
		t.Errorf("workspace 5 scope = %+v, want max_retries 4 from its two servers", scopes[0])
	}
	if *scopes[1].WorkspaceID != 6 || scopes[1].MaxRetries != 1 {
		t.Errorf("workspace 6 scope = %+v", scopes[1])
	}
	if scopes[2].WorkspaceID != nil || scopes[2].UserID != 10 || scopes[2].MaxRetries != 3 {
		t.Errorf("account scope = %+v, want user 10 with max_retries 3", scopes[2])
	}
}

func TestRetryDecision(t *testing.T) {
	now := time.Now()
	paused := now.Add(time.Minute)
	billing := server(1, 10, ws(5), 2, "billing@example.com")
	catchAll := server(2, 10, ws(5), 5)
	noRetries := server(3, 10, ws(5), 0, "noreply@example.com")
	pausedBilling := billing
	pausedBilling.CircuitOpenUntil = &paused
	pausedCatchAll := catchAll
	pausedCatchAll.CircuitOpenUntil = &paused

	tests := []struct {
		name    string
		servers []models.SMTPServer
		sender  string
		retries int
		want    bool
	}{
		{"under the sender's own server limit", []models.SMTPServer{billing, catchAll}, "Billing <billing@example.com>", 1, true},
		{"the sender's server limit applies, not the scope's highest", []models.SMTPServer{billing, catchAll}, "billing@example.com", 2, false},
		{"catch-all limit for other senders", []models.SMTPServer{billing, catchAll}, "info@example.com", 4, true},
		{"sender's server has retries off", []models.SMTPServer{noRetries, catchAll}, "noreply@example.com", 0, false},
		{"no server allows the sender", []models.SMTPServer{billing}, "info@example.com", 0, false},
		{"first choice paused, failover available", []models.SMTPServer{pausedBilling, catchAll}, "billing@example.com", 0, true},
		{"every candidate paused", []models.SMTPServer{pausedBilling, pausedCatchAll}, "billing@example.com", 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			em := &models.Email{Sender: tt.sender, RetryCount: tt.retries}
			if got, reason := retryDecision(tt.servers, em, now); got != tt.want {
				t.Fatalf("retry = %v (%s), want %v", got, reason, tt.want)
			}
		})
	}
}
