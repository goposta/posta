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
package smtprelay

import (
	"strings"
	"testing"

	"github.com/goposta/posta/internal/services/inbound"
)

func TestRelayAttachmentsSanitizesContentID(t *testing.T) {
	got := relayAttachments([]inbound.ParsedAttachment{
		{Filename: "a.png", ContentID: "logo"},
		{Filename: "b.png", ContentID: "logo"},
		{Filename: "c.png", ContentID: "has space"},
		{Filename: "d.png", ContentID: strings.Repeat("x", 300)},
		{Filename: "e.pdf"},
		{Filename: "f.png", ContentID: "banner@acme.test"},
	})
	want := []string{"logo", "", "", "", "", "banner@acme.test"}
	for i, a := range got {
		if a.ContentID != want[i] {
			t.Errorf("%s: content id = %q, want %q", a.Filename, a.ContentID, want[i])
		}
	}
}
