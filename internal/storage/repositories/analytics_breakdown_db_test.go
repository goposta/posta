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

package repositories

import (
	"testing"
	"time"

	"github.com/goposta/posta/internal/models"
	"github.com/lib/pq"
)

func TestWorkspaceBreakdownAndFailures(t *testing.T) {
	db := testDB(t)
	tx := db.Begin()
	t.Cleanup(func() { tx.Rollback() })
	if err := tx.AutoMigrate(&models.Email{}, &models.Bounce{}); err != nil {
		t.Skipf("skipping: cannot migrate email schema: %v", err)
	}
	user := createUser(t, tx, "breakdown-owner@test.local")
	ws := uintPtr(90201)
	mk := func(tpl, to string, status models.EmailStatus, errMsg string) *models.Email {
		e := &models.Email{UserID: user, WorkspaceID: ws, Sender: "noreply@acme.com", Subject: "s", TemplateName: tpl,
			Recipients: pq.StringArray{to}, Status: status, ErrorMessage: errMsg}
		if err := tx.Create(e).Error; err != nil {
			t.Fatalf("create email: %v", err)
		}
		return e
	}
	mk("welcome", "Ann Lee <a@Acme.com>", models.EmailStatusSent, "")
	mk("welcome", "b@acme.com", models.EmailStatusSent, "")
	bounced := mk("welcome", "c@gone.dev", models.EmailStatusSent, "")
	mk("welcome", "d@gone.dev", models.EmailStatusFailed, "550 5.1.1 <d@gone.dev>: User unknown")
	mk("", "e@gone.dev", models.EmailStatusFailed, "550 5.1.1 <e@gone.dev>: User unknown")
	mk("", "f@acme.com", models.EmailStatusFailed, "the connection was refused")
	mk("", "g@acme.com", models.EmailStatusSuppressed, "")
	other := &models.Email{UserID: user, WorkspaceID: uintPtr(90202), Sender: "x@acme.com", Subject: "s", TemplateName: "welcome",
		Recipients: pq.StringArray{"z@acme.com"}, Status: models.EmailStatusFailed, ErrorMessage: "550 5.1.1 <z@acme.com>: User unknown"}
	if err := tx.Create(other).Error; err != nil {
		t.Fatalf("create foreign email: %v", err)
	}
	if err := tx.Create(&models.Bounce{UserID: user, WorkspaceID: ws, EmailID: bounced.ID, Recipient: "c@gone.dev", Type: models.BounceTypeHard}).Error; err != nil {
		t.Fatalf("create bounce: %v", err)
	}

	repo := NewAnalyticsRepository(tx)
	from, to := time.Now().Add(-time.Hour), time.Now().Add(time.Hour)

	byTpl, err := repo.WorkspaceBreakdown(*ws, from, to, BreakdownByTemplate)
	if err != nil {
		t.Fatalf("template breakdown: %v", err)
	}
	if len(byTpl) != 2 || byTpl[0].Key != "welcome" || byTpl[0].Total != 4 || byTpl[0].Sent != 3 || byTpl[0].Failed != 1 ||
		byTpl[0].Bounced != 1 || byTpl[0].DeliveryRate != 75 || byTpl[0].BounceRate != 25 {
		t.Fatalf("template breakdown = %+v", byTpl)
	}
	if byTpl[1].Key != "" || byTpl[1].Total != 3 || byTpl[1].Suppressed != 1 {
		t.Fatalf("no-template row = %+v", byTpl[1])
	}

	byDomain, err := repo.WorkspaceBreakdown(*ws, from, to, BreakdownByDomain)
	if err != nil {
		t.Fatalf("domain breakdown: %v", err)
	}
	if len(byDomain) != 2 || byDomain[0].Key != "acme.com" || byDomain[0].Total != 4 || byDomain[1].Key != "gone.dev" || byDomain[1].Failed != 2 {
		t.Fatalf("domain breakdown = %+v, want acme.com lowercased and gone.dev", byDomain)
	}

	if _, err := repo.WorkspaceBreakdown(*ws, from, to, "sender"); err != ErrUnknownBreakdown {
		t.Fatalf("unknown dimension: err = %v", err)
	}

	reasons, err := repo.WorkspaceFailureReasons(*ws, from, to, 5)
	if err != nil {
		t.Fatalf("failure reasons: %v", err)
	}
	if len(reasons) != 2 || reasons[0].Reason != "550 5.1.1 <address>: User unknown" || reasons[0].Count != 2 ||
		reasons[0].Kind != FailureKindRejected || reasons[1].Kind != FailureKindServer {
		t.Fatalf("failure reasons = %+v", reasons)
	}

	counts, err := NewEmailRepository(tx).StatusCountsFiltered(ResourceScope{UserID: user, WorkspaceID: ws}, ParseSearchQuery("status:sent to:acme.com"))
	if err != nil {
		t.Fatalf("status counts: %v", err)
	}
	got := map[string]int64{}
	for _, c := range counts {
		got[c.Status] = c.Count
	}
	if len(got) != 3 || got["sent"] != 2 || got["failed"] != 1 || got["suppressed"] != 1 {
		t.Fatalf("status counts = %v, want every status of the search, status: ignored", got)
	}
}
