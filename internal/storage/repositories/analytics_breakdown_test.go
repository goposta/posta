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

import "testing"

func TestNormalizeFailure(t *testing.T) {
	tests := []struct{ in, want string }{
		{"550 5.1.1 <a.b@miabi.dev>: Recipient address rejected: User unknown", "550 5.1.1 <address>: Recipient address rejected: User unknown"},
		{"550 5.1.1 <other@example.com>: Recipient address rejected: User unknown", "550 5.1.1 <address>: Recipient address rejected: User unknown"},
		{"no SMTP server allows sender \"alerts@acme.com\"", "no SMTP server allows sender <address>"},
		{"  the connection\n was refused ", "the connection was refused"},
		{"", "Unknown error"},
	}
	for _, tc := range tests {
		if got := NormalizeFailure(tc.in); got != tc.want {
			t.Errorf("NormalizeFailure(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestClassifyFailure(t *testing.T) {
	tests := []struct{ in, want string }{
		{"550 5.1.1 <address>: User unknown", FailureKindRejected},
		{"452 4.2.2 Mailbox full", FailureKindTemporary},
		{"421 Too many connections", FailureKindServer},
		{"SMTP dial failed: the connection was refused", FailureKindServer},
		{"authentication failed", FailureKindServer},
		{"no SMTP server allows sender <address>", FailureKindSetup},
		{"something odd", FailureKindOther},
	}
	for _, tc := range tests {
		if got := ClassifyFailure(tc.in); got != tc.want {
			t.Errorf("ClassifyFailure(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
