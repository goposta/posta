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

	byTpl, err := repo.WorkspaceBreakdown(*ws, from, to, BreakdownByTemplate, AnalyticsFilter{})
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

	byDomain, err := repo.WorkspaceBreakdown(*ws, from, to, BreakdownByDomain, AnalyticsFilter{})
	if err != nil {
		t.Fatalf("domain breakdown: %v", err)
	}
	if len(byDomain) != 2 || byDomain[0].Key != "acme.com" || byDomain[0].Total != 4 || byDomain[1].Key != "gone.dev" || byDomain[1].Failed != 2 {
		t.Fatalf("domain breakdown = %+v, want acme.com lowercased and gone.dev", byDomain)
	}

	if _, err := repo.WorkspaceBreakdown(*ws, from, to, "subject", AnalyticsFilter{}); err != ErrUnknownBreakdown {
		t.Fatalf("unknown dimension: err = %v", err)
	}

	reasons, err := repo.WorkspaceFailureReasons(*ws, from, to, 5, AnalyticsFilter{})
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

func TestWorkspaceAnalyticsFilter(t *testing.T) {
	db := testDB(t)
	tx := db.Begin()
	t.Cleanup(func() { tx.Rollback() })
	if err := tx.AutoMigrate(&models.APIKey{}, &models.SMTPServer{}, &models.Email{}, &models.Bounce{},
		&models.Campaign{}, &models.Subscriber{}, &models.CampaignMessage{}); err != nil {
		t.Skipf("skipping: cannot migrate schema: %v", err)
	}
	user := createUser(t, tx, "filter-owner@test.local")
	ws := uintPtr(90301)
	key := &models.APIKey{UserID: user, WorkspaceID: ws, Name: "Backend", KeyHash: "x", KeyPrefix: "pk_filter"}
	pool := &models.SMTPServer{UserID: user, WorkspaceID: ws, Name: "Pool", Host: "10.0.0.6", Port: 25}
	camp := &models.Campaign{UserID: user, WorkspaceID: ws, Name: "c", Subject: "s", FromEmail: "news@acme.com", TemplateID: 1, ListID: 1}
	sub := &models.Subscriber{UserID: user, WorkspaceID: ws, Email: "sub@acme.com"}
	for _, row := range []any{key, pool, camp, sub} {
		if err := tx.Create(row).Error; err != nil {
			t.Fatalf("create fixture: %v", err)
		}
	}
	mk := func(sender, tpl string, keyID, serverID *uint, status models.EmailStatus) *models.Email {
		e := &models.Email{UserID: user, WorkspaceID: ws, Sender: sender, Subject: "s", TemplateName: tpl, APIKeyID: keyID,
			SMTPServerID: serverID, Recipients: pq.StringArray{"r@acme.com"}, Status: status}
		if err := tx.Create(e).Error; err != nil {
			t.Fatalf("create email: %v", err)
		}
		return e
	}
	apiMail := mk("Billing <Billing@Acme.com>", "invoice", &key.ID, &pool.ID, models.EmailStatusSent)
	mk("billing@acme.com", "invoice", &key.ID, nil, models.EmailStatusFailed)
	campMail := mk("news@acme.com", "newsletter", nil, &pool.ID, models.EmailStatusSent)
	mk("alerts@acme.com", "", nil, nil, models.EmailStatusSent)
	if err := tx.Create(&models.CampaignMessage{CampaignID: camp.ID, SubscriberID: sub.ID, EmailID: &campMail.ID}).Error; err != nil {
		t.Fatalf("create campaign message: %v", err)
	}
	if err := tx.Create(&models.Bounce{UserID: user, WorkspaceID: ws, EmailID: apiMail.ID, Recipient: "r@acme.com", Type: models.BounceTypeHard}).Error; err != nil {
		t.Fatalf("create bounce: %v", err)
	}

	repo := NewAnalyticsRepository(tx)
	from, to := time.Now().Add(-time.Hour), time.Now().Add(time.Hour)
	total := func(f AnalyticsFilter) int64 {
		t.Helper()
		rows, err := repo.WorkspaceStatusBreakdown(*ws, from, to, f)
		if err != nil {
			t.Fatalf("status breakdown: %v", err)
		}
		var n int64
		for _, r := range rows {
			n += r.Count
		}
		return n
	}
	cases := []struct {
		name string
		f    AnalyticsFilter
		want int64
	}{
		{"none", AnalyticsFilter{}, 4},
		{"sender address inside a display name", AnalyticsFilter{Senders: []string{"billing@acme.com"}}, 2},
		{"template", AnalyticsFilter{Templates: []string{"newsletter"}}, 1},
		{"server", AnalyticsFilter{ServerIDs: []uint{pool.ID}}, 2},
		{"source api", AnalyticsFilter{Sources: []string{SourceAPI}}, 2},
		{"source campaign", AnalyticsFilter{Sources: []string{SourceCampaign}}, 1},
		{"source other", AnalyticsFilter{Sources: []string{SourceOther}}, 1},
		{"sources ORed", AnalyticsFilter{Sources: []string{SourceCampaign, SourceOther}}, 2},
		{"fields ANDed", AnalyticsFilter{ServerIDs: []uint{pool.ID}, Sources: []string{SourceAPI}}, 1},
	}
	for _, c := range cases {
		if got := total(c.f); got != c.want {
			t.Errorf("%s: total = %d, want %d", c.name, got, c.want)
		}
	}

	bounces, err := repo.WorkspaceBounceRateTrends(*ws, from, to, AnalyticsFilter{Sources: []string{SourceCampaign}})
	if err != nil {
		t.Fatalf("bounce trends: %v", err)
	}
	for _, b := range bounces {
		if b.Total != 0 {
			t.Fatalf("campaign bounces = %+v, want none: the bounce belongs to an API email", bounces)
		}
	}
	bounces, err = repo.WorkspaceBounceRateTrends(*ws, from, to, AnalyticsFilter{Sources: []string{SourceAPI}})
	if err != nil {
		t.Fatalf("bounce trends: %v", err)
	}
	var hard int64
	for _, b := range bounces {
		hard += b.Hard
	}
	if hard != 1 {
		t.Fatalf("api bounces = %+v, want one hard bounce", bounces)
	}

	bySender, err := repo.WorkspaceBreakdown(*ws, from, to, BreakdownBySender, AnalyticsFilter{Sources: []string{SourceAPI}})
	if err != nil {
		t.Fatalf("sender breakdown: %v", err)
	}
	if len(bySender) != 1 || bySender[0].Key != "billing@acme.com" || bySender[0].Total != 2 {
		t.Fatalf("sender breakdown = %+v", bySender)
	}
}
