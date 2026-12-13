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

package models

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
)

// TemplateContentHashVersion prefixes every hash, so a future canonical form can coexist with v1.
const TemplateContentHashVersion = "v1"

// TemplateContentHash fingerprints a version's content (stylesheet name and localizations) per docs/docs/templates/content-hash.md.
func TemplateContentHash(styleSheetName string, localizations []TemplateLocalization) string {
	locs := make([]TemplateLocalization, len(localizations))
	copy(locs, localizations)
	sort.Slice(locs, func(i, j int) bool { return locs[i].Language < locs[j].Language })

	var b strings.Builder
	b.WriteString("posta-template-content-v1\n")
	field := func(name, value string) {
		value = normalizeHashedText(value)
		fmt.Fprintf(&b, "%s %d\n%s\n", name, len(value), value)
	}
	field("stylesheet", styleSheetName)
	for _, l := range locs {
		field("language", l.Language)
		field("subject", l.SubjectTemplate)
		field("html", l.HTMLTemplate)
		field("text", l.TextTemplate)
	}
	sum := sha256.Sum256([]byte(b.String()))
	return TemplateContentHashVersion + ":" + hex.EncodeToString(sum[:])
}

// normalizeHashedText ignores line-ending style and trailing whitespace, which editors and git change freely.
func normalizeHashedText(s string) string {
	return strings.TrimRight(strings.ReplaceAll(s, "\r\n", "\n"), " \t\n")
}
