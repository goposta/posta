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
	"testing"
	"time"

	"github.com/goposta/posta/internal/models"
	"github.com/lib/pq"
)

func TestResolveSMTPServers(t *testing.T) {
	now := time.Now()
	later := now.Add(3 * time.Minute)
	servers := []models.SMTPServer{
		{ID: 1, Name: "Bulk", Status: models.SMTPStatusEnabled, Priority: 0, Weight: 1},
		{ID: 2, Name: "Billing", Status: models.SMTPStatusEnabled, Priority: 5, AllowedEmails: pq.StringArray{"Billing@Acme.com"}},
		{ID: 3, Name: "Backup", Status: models.SMTPStatusEnabled, Priority: 10, CircuitOpenUntil: &later},
		{ID: 4, Name: "Old", Status: models.SMTPStatusDisabled},
		{ID: 5, Name: "Broken", Status: models.SMTPStatusInvalid},
		{ID: 6, Name: "Alerts", Status: models.SMTPStatusEnabled, AllowedEmails: pq.StringArray{"alerts@acme.com"}},
	}

	res := ResolveSMTPServers(servers, "billing@acme.com", now)
	if res.Problem != "" {
		t.Fatalf("problem = %q, want none", res.Problem)
	}
	order := make([]uint, 0, len(res.Candidates))
	for _, c := range res.Candidates {
		order = append(order, c.ID)
	}
	if len(order) != 3 || order[0] != 2 || order[1] != 1 || order[2] != 3 {
		t.Fatalf("candidates = %v, want the listed server first, then catch-alls by priority", order)
	}
	if res.Candidates[0].Match != "listed" || res.Candidates[1].Match != "any_sender" {
		t.Fatalf("matches = %q, %q", res.Candidates[0].Match, res.Candidates[1].Match)
	}
	if res.Candidates[2].PausedUntil == nil || res.Candidates[1].PausedUntil != nil {
		t.Fatal("only the server with an open circuit is paused")
	}
	reasons := map[uint]string{}
	for _, s := range res.Skipped {
		reasons[s.ID] = s.Reason
	}
	if len(reasons) != 3 || reasons[4] != models.SMTPStatusDisabled || reasons[5] != models.SMTPStatusInvalid || reasons[6] != "sender_not_allowed" {
		t.Fatalf("skipped = %v", reasons)
	}

	onlyListed := []models.SMTPServer{servers[5]}
	if res := ResolveSMTPServers(onlyListed, "other@acme.com", now); res.Problem != "sender_not_allowed" || len(res.Candidates) != 0 {
		t.Fatalf("problem = %q, candidates = %d", res.Problem, len(res.Candidates))
	}
	if res := ResolveSMTPServers(servers[3:5], "x@acme.com", now); res.Problem != "no_enabled_server" || len(res.Skipped) != 2 {
		t.Fatalf("problem = %q, skipped = %d", res.Problem, len(res.Skipped))
	}
}
