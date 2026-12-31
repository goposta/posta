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

package domain

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/goposta/posta/internal/models"
)

func TestRequiredRecordsHaveNoPlaceholders(t *testing.T) {
	b, err := json.Marshal(RequiredRecords(&models.Domain{Domain: "acme.org", VerificationToken: "tok"}))
	if err != nil {
		t.Fatal(err)
	}
	got := string(b)
	for _, bad := range []string{placeholderSPF, placeholderDKIM, `"spf"`, `"dkim"`} {
		if strings.Contains(got, bad) {
			t.Errorf("records contain %s: %s", bad, got)
		}
	}
	for _, want := range []string{"posta-verification=tok", "_dmarc.acme.org"} {
		if !strings.Contains(got, want) {
			t.Errorf("records miss %s: %s", want, got)
		}
	}
}

func TestPlaceholderRecordsAreRecognised(t *testing.T) {
	for record, want := range map[string]bool{
		"v=spf1 include:_spf.posta ~all":                           true,
		"v=spf1 include:_spf.google.com ?Include:_spf.posta. -all": true,
		"v=spf1 include:_spf.google.com ~all":                      false,
		"v=spf1 include:_spf.posta.example ~all":                   false,
	} {
		if got := hasPlaceholderSPF(record); got != want {
			t.Errorf("hasPlaceholderSPF(%q) = %v, want %v", record, got, want)
		}
	}
	if !isPlaceholderDKIM("posta._domainkey.posta.") || isPlaceholderDKIM("k1.dkim.provider.example.") {
		t.Error("placeholder DKIM target not told apart from a real one")
	}
}
