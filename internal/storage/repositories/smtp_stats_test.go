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
)

func TestBuildSMTPServerStats(t *testing.T) {
	day := func(s string) time.Time {
		d, _ := time.Parse("2006-01-02", s)
		return d
	}
	early := day("2026-12-02").Add(9 * time.Hour)
	late := day("2026-12-04").Add(15 * time.Hour)
	rows := []models.SMTPServerDailyStat{
		{Day: day("2026-12-02"), Sent: 8, Rejected: 1, Faults: 1, LastSentAt: &early},
		{Day: day("2026-12-04"), Sent: 2, LastSentAt: &late},
	}
	got := buildSMTPServerStats(7, rows, day("2026-12-01"), day("2026-12-04"))

	if got.SMTPServerID != 7 || got.From != "2026-12-01" || got.To != "2026-12-04" {
		t.Fatalf("header = %+v", got)
	}
	if len(got.Daily) != 4 || got.Daily[0].Sent != 0 || got.Daily[1].Sent != 8 || got.Daily[2].Sent != 0 || got.Daily[3].Sent != 2 {
		t.Fatalf("daily = %+v, want a gapless 4-day series", got.Daily)
	}
	if got.Sent != 10 || got.Rejected != 1 || got.Faults != 1 {
		t.Fatalf("totals = %d/%d/%d, want 10/1/1", got.Sent, got.Rejected, got.Faults)
	}
	if got.SuccessRate < 0.833 || got.SuccessRate > 0.834 {
		t.Fatalf("success rate = %v, want 10/12", got.SuccessRate)
	}
	if got.LastSentAt == nil || !got.LastSentAt.Equal(late) {
		t.Fatalf("last sent = %v, want %v", got.LastSentAt, late)
	}
}

func TestBuildSMTPServerStatsEmpty(t *testing.T) {
	now := time.Now()
	got := buildSMTPServerStats(1, nil, now, now)
	if len(got.Daily) != 1 || got.SuccessRate != 0 || got.LastSentAt != nil {
		t.Fatalf("got %+v, want one empty day and no rate", got)
	}
}
