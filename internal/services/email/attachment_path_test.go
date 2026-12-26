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

package email

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/goposta/posta/internal/models"
	"github.com/goposta/posta/internal/storage/blob"
)

func TestAttachmentFilenameCannotLeaveItsEmail(t *testing.T) {
	root := t.TempDir()
	base := filepath.Join(root, "blobs")
	store, err := blob.New(blob.Config{Provider: "fs", FSBasePath: base})
	if err != nil {
		t.Fatal(err)
	}
	s := &Service{}
	s.SetBlobStore(store)
	ctx := context.Background()

	att := pdfReport()
	att.Filename = "/../../../../escaped"
	stored, err := s.persistAttachments(ctx, "uuid-1", []models.Attachment{att})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "escaped")); !os.IsNotExist(err) {
		t.Fatalf("file written outside the blob directory: %v", err)
	}
	if files, _ := os.ReadDir(filepath.Join(base, "emails", "uuid-1")); len(files) != 1 {
		t.Fatalf("want one file in the email's own directory, got %v", files)
	}
	loaded, err := LoadAttachments(ctx, &models.Email{AttachmentsJSON: stored}, store)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded) != 1 || loaded[0].Filename != att.Filename || loaded[0].Content != att.Content {
		t.Fatalf("loaded = %+v", loaded)
	}
}
