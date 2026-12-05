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
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func TestParseAnalyticsFilter(t *testing.T) {
	f, err := ParseAnalyticsFilter("3, 7,3", "welcome,,invoice", "Billing@Acme.com", "API,campaign")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	want := AnalyticsFilter{ServerIDs: []uint{3, 7}, Templates: []string{"welcome", "invoice"},
		Senders: []string{"billing@acme.com"}, Sources: []string{"api", "campaign"}}
	if !reflect.DeepEqual(f, want) {
		t.Fatalf("filter = %+v, want %+v", f, want)
	}
	if empty, _ := ParseAnalyticsFilter("", " ", "", ""); !empty.Empty() {
		t.Fatalf("blank values should give an empty filter: %+v", empty)
	}

	bad := [][4]string{
		{"x", "", "", ""},
		{"0", "", "", ""},
		{"", "", "", "webhook"},
		{"", manyTemplates(maxFilterValues + 1), "", ""},
	}
	for _, in := range bad {
		if _, err := ParseAnalyticsFilter(in[0], in[1], in[2], in[3]); !errors.Is(err, ErrInvalidAnalyticsFilter) {
			t.Errorf("ParseAnalyticsFilter(%q) err = %v, want ErrInvalidAnalyticsFilter", in, err)
		}
	}
}

func manyTemplates(n int) string {
	names := make([]string, n)
	for i := range names {
		names[i] = "t" + strconv.Itoa(i)
	}
	return strings.Join(names, ",")
}
