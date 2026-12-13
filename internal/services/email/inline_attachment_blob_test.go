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
	"testing"

	"github.com/goposta/posta/internal/models"
	"github.com/goposta/posta/internal/storage/blob"
)

// uploadAttachments rebuilds each attachment, so a field it forgets is lost for every blob-backed send and retry.
func TestBlobRoundTripKeepsContentID(t *testing.T) {
	store, err := blob.New(blob.Config{Provider: "fs", FSBasePath: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	s := &Service{}
	s.SetBlobStore(store)
	ctx := context.Background()

	stored, err := s.persistAttachments(ctx, "uuid-1", []models.Attachment{inlineLogo(), pdfReport()})
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadAttachments(ctx, &models.Email{AttachmentsJSON: stored}, store)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded) != 2 || loaded[0].ContentID != "logo" || loaded[1].ContentID != "" {
		t.Fatalf("loaded = %+v", loaded)
	}
	if loaded[0].Content != inlineLogo().Content || loaded[0].StorageKey == "" {
		t.Errorf("content did not come back from blob storage: %+v", loaded[0])
	}
}
