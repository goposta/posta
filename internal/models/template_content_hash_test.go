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

import "testing"

const (
	vectorHash = "v1:2dcfefc7c241951e65ec88cbc67e691c5945f98a58e888296333672998ffae59"
	emptyHash  = "v1:795f95226003ab9e5ef40e00ae0c846ec40f6670b7edd70738f19c9828afe979"
)

func vectorLocalizations() []TemplateLocalization {
	return []TemplateLocalization{
		{Language: "fr", SubjectTemplate: "Bonjour {{name}}", HTMLTemplate: "<p>Bonjour</p>"},
		{Language: "en", SubjectTemplate: "Hello {{name}}", HTMLTemplate: "<p>Hi {{name}}</p>", TextTemplate: "Hi {{name}}"},
	}
}

func TestTemplateContentHashVector(t *testing.T) {
	if got := TemplateContentHash("brand", vectorLocalizations()); got != vectorHash {
		t.Fatalf("hash = %s, want %s", got, vectorHash)
	}
	if got := TemplateContentHash("", nil); got != emptyHash {
		t.Fatalf("empty hash = %s, want %s", got, emptyHash)
	}
}

func TestTemplateContentHashNormalizes(t *testing.T) {
	locs := vectorLocalizations()
	locs[1].HTMLTemplate = "<p>Hi {{name}}</p>\r\n  \t\n"
	locs[1].TextTemplate = "Hi {{name}}\r\n"
	if got := TemplateContentHash("brand", locs); got != vectorHash {
		t.Fatalf("normalized hash = %s, want %s", got, vectorHash)
	}
	if locs[0].Language != "fr" {
		t.Fatal("input slice was reordered")
	}
}

func TestTemplateContentHashDistinguishes(t *testing.T) {
	cases := map[string]func(ls []TemplateLocalization) (string, []TemplateLocalization){
		"stylesheet": func(ls []TemplateLocalization) (string, []TemplateLocalization) { return "other", ls },
		"subject": func(ls []TemplateLocalization) (string, []TemplateLocalization) {
			ls[0].SubjectTemplate += "!"
			return "brand", ls
		},
		"leading whitespace": func(ls []TemplateLocalization) (string, []TemplateLocalization) {
			ls[0].HTMLTemplate = " " + ls[0].HTMLTemplate
			return "brand", ls
		},
		"field boundary": func(ls []TemplateLocalization) (string, []TemplateLocalization) {
			ls[1].HTMLTemplate, ls[1].TextTemplate = ls[1].HTMLTemplate+"Hi", " {{name}}"
			return "brand", ls
		},
		"dropped language": func(ls []TemplateLocalization) (string, []TemplateLocalization) { return "brand", ls[1:] },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			ss, ls := mutate(vectorLocalizations())
			if got := TemplateContentHash(ss, ls); got == vectorHash {
				t.Fatalf("hash unchanged after %s change", name)
			}
		})
	}
}
