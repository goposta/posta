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

package blob

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFSStoreRejectsKeysOutsideTheBaseDirectory(t *testing.T) {
	root := t.TempDir()
	store, err := newFSStore(Config{FSBasePath: filepath.Join(root, "blobs")})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	outside := filepath.Join(root, "outside")
	if err := os.WriteFile(outside, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"../outside", "emails/u/0_/../../../../outside", "/etc/passwd", ""} {
		if err := store.Put(ctx, key, strings.NewReader("x"), ""); err == nil {
			t.Errorf("Put(%q) succeeded", key)
		}
		if rc, err := store.Get(ctx, key); err == nil {
			_ = rc.Close()
			t.Errorf("Get(%q) succeeded", key)
		}
		if err := store.Delete(ctx, key); err == nil {
			t.Errorf("Delete(%q) succeeded", key)
		}
	}
	if got, err := os.ReadFile(outside); err != nil || string(got) != "keep" {
		t.Fatalf("outside file changed: %q, %v", got, err)
	}
}

func TestSafeName(t *testing.T) {
	for in, want := range map[string]string{
		"report.pdf":      "report.pdf",
		"/../../etc/pass": "_.._.._etc_pass",
		`..\x`:            ".._x",
		"a\x00b":          "a_b",
	} {
		if got := SafeName(in); got != want {
			t.Errorf("SafeName(%q) = %q, want %q", in, got, want)
		}
	}
	if got := SafeName(strings.Repeat("a", 300) + ".pdf"); len(got) != maxSafeNameLen || !strings.HasSuffix(got, ".pdf") {
		t.Errorf("long name = %q", got)
	}
}
