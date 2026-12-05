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
	"errors"
	"testing"

	"github.com/goposta/posta/internal/models"
)

func smtpServer(id uint, allowed ...string) models.SMTPServer {
	s := models.SMTPServer{AllowedEmails: allowed}
	s.ID = id
	return s
}

func TestRankSMTPServersForSender(t *testing.T) {
	restricted := []models.SMTPServer{
		smtpServer(1, "noreply@example.com"),
		smtpServer(2, "support@example.com"),
		smtpServer(3, "billing@example.com"),
	}
	withCatchAll := []models.SMTPServer{
		smtpServer(4),
		smtpServer(5, "support@example.com"),
		smtpServer(6),
	}
	duplicates := []models.SMTPServer{
		smtpServer(7, "support@example.com"),
		smtpServer(8, "support@example.com"),
	}

	tests := []struct {
		name    string
		servers []models.SMTPServer
		sender  string
		wantID  uint
		wantErr error
	}{
		{"first listed sender", restricted, "noreply@example.com", 1, nil},
		{"second listed sender", restricted, "support@example.com", 2, nil},
		{"third listed sender", restricted, "billing@example.com", 3, nil},
		{"case-insensitive match", restricted, "Support@Example.com", 2, nil},
		{"unmatched sender", restricted, "sales@example.com", 0, ErrSenderNotAllowed},
		{"explicit match beats catch-all", withCatchAll, "support@example.com", 5, nil},
		{"unmatched sender uses first catch-all", withCatchAll, "sales@example.com", 4, nil},
		{"several matches take the first", duplicates, "support@example.com", 7, nil},
		{"no servers", nil, "support@example.com", 0, ErrNoSMTPServer},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := RankSMTPServersForSender(tt.servers, tt.sender)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("err = %v, want %v", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got[0].ID != tt.wantID {
				t.Fatalf("server = %d, want %d", got[0].ID, tt.wantID)
			}
		})
	}
}

func TestRankSMTPServersForSenderOrder(t *testing.T) {
	servers := []models.SMTPServer{
		smtpServer(1),
		smtpServer(2, "billing@example.com"),
		smtpServer(3, "support@example.com"),
		smtpServer(4),
		smtpServer(5, "support@example.com"),
	}
	got, err := RankSMTPServersForSender(servers, "support@example.com")
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]uint, 0, len(got))
	for _, s := range got {
		ids = append(ids, s.ID)
	}
	want := []uint{3, 5, 1, 4}
	if len(ids) != len(want) {
		t.Fatalf("ids = %v, want %v", ids, want)
	}
	for i := range want {
		if ids[i] != want[i] {
			t.Fatalf("ids = %v, want %v", ids, want)
		}
	}
}
