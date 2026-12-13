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

func TestTemplateContentHashFollowsWrites(t *testing.T) {
	db := testDB(t)
	if err := db.AutoMigrate(&models.Template{}, &models.TemplateVersion{}, &models.TemplateLocalization{}); err != nil {
		t.Skipf("skipping: cannot migrate test schema: %v", err)
	}
	tx := db.Begin()
	t.Cleanup(func() { tx.Rollback() })

	userID := createUser(t, tx, "content-hash@test.local")
	ws := uintPtr(90101)
	ss := &models.StyleSheet{UserID: userID, WorkspaceID: ws, Name: "brand", CSS: "p{}"}
	if err := NewStyleSheetRepository(tx).Create(ss); err != nil {
		t.Fatalf("create stylesheet: %v", err)
	}
	tmpl := &models.Template{UserID: userID, WorkspaceID: ws, Name: "content-hash"}
	templates := NewTemplateRepository(tx)
	if err := templates.Create(tmpl); err != nil {
		t.Fatalf("create template: %v", err)
	}

	versions := NewTemplateVersionRepository(tx)
	locs := NewTemplateLocalizationRepository(tx)
	v := &models.TemplateVersion{TemplateID: tmpl.ID, Version: 1, StyleSheetID: &ss.ID}
	if err := versions.Create(v); err != nil {
		t.Fatalf("create version: %v", err)
	}
	en := &models.TemplateLocalization{VersionID: v.ID, Language: "en", SubjectTemplate: "Hello {{name}}", HTMLTemplate: "<p>Hi {{name}}</p>", TextTemplate: "Hi {{name}}"}
	fr := &models.TemplateLocalization{VersionID: v.ID, Language: "fr", SubjectTemplate: "Bonjour {{name}}", HTMLTemplate: "<p>Bonjour</p>"}
	for _, l := range []*models.TemplateLocalization{fr, en} {
		if err := locs.Create(l); err != nil {
			t.Fatalf("create localization %s: %v", l.Language, err)
		}
	}
	tmpl.ActiveVersionID = &v.ID
	if err := templates.Update(tmpl); err != nil {
		t.Fatalf("activate: %v", err)
	}

	active := func() string {
		t.Helper()
		hashes, err := templates.ActiveContentHashes([]uint{tmpl.ID})
		if err != nil {
			t.Fatalf("ActiveContentHashes: %v", err)
		}
		return hashes[tmpl.ID]
	}
	const vector = "v1:2dcfefc7c241951e65ec88cbc67e691c5945f98a58e888296333672998ffae59"
	if got := active(); got != vector {
		t.Fatalf("after create: %s, want %s", got, vector)
	}

	fr.TextTemplate = "Bonjour"
	if err := locs.Update(fr); err != nil {
		t.Fatalf("update localization: %v", err)
	}
	edited := active()
	if edited == vector {
		t.Fatal("hash unchanged after localization update")
	}

	if err := locs.Delete(fr.ID); err != nil {
		t.Fatalf("delete localization: %v", err)
	}
	enOnly := models.TemplateContentHash("brand", []models.TemplateLocalization{*en})
	if got := active(); got != enOnly {
		t.Fatalf("after delete: %s, want %s", got, enOnly)
	}

	if err := NewStyleSheetRepository(tx).Delete(ss.ID); err != nil {
		t.Fatalf("delete stylesheet: %v", err)
	}
	detached := models.TemplateContentHash("", []models.TemplateLocalization{*en})
	if got := active(); got != detached {
		t.Fatalf("after stylesheet delete: %s, want %s", got, detached)
	}

	imported := &models.Template{UserID: userID, WorkspaceID: ws, Name: "content-hash-import"}
	err := templates.CreateWithVersions(imported, []ImportVersion{{
		IsActive:      true,
		Localizations: []ImportLocalization{{Language: "en", SubjectTemplate: en.SubjectTemplate, HTMLTemplate: en.HTMLTemplate, TextTemplate: en.TextTemplate}},
	}})
	if err != nil {
		t.Fatalf("CreateWithVersions: %v", err)
	}
	hashes, err := templates.ActiveContentHashes([]uint{imported.ID})
	if err != nil {
		t.Fatalf("ActiveContentHashes: %v", err)
	}
	if hashes[imported.ID] != detached {
		t.Fatalf("imported hash %s, want %s", hashes[imported.ID], detached)
	}
}

func TestActivateVersionGuard(t *testing.T) {
	db := testDB(t)
	if err := db.AutoMigrate(&models.Template{}, &models.TemplateVersion{}, &models.TemplateLocalization{}); err != nil {
		t.Skipf("skipping: cannot migrate test schema: %v", err)
	}
	tx := db.Begin()
	t.Cleanup(func() { tx.Rollback() })

	userID := createUser(t, tx, "activate-guard@test.local")
	templates := NewTemplateRepository(tx)
	versions := NewTemplateVersionRepository(tx)
	tmpl := &models.Template{UserID: userID, WorkspaceID: uintPtr(90102), Name: "activate-guard"}
	if err := templates.Create(tmpl); err != nil {
		t.Fatalf("create template: %v", err)
	}
	v1 := &models.TemplateVersion{TemplateID: tmpl.ID, Version: 1}
	v2 := &models.TemplateVersion{TemplateID: tmpl.ID, Version: 2}
	for _, v := range []*models.TemplateVersion{v1, v2} {
		if err := versions.Create(v); err != nil {
			t.Fatalf("create version: %v", err)
		}
	}
	if err := NewTemplateLocalizationRepository(tx).Create(&models.TemplateLocalization{VersionID: v2.ID, Language: "en", SubjectTemplate: "Hi"}); err != nil {
		t.Fatalf("create localization: %v", err)
	}
	v2hash := models.TemplateContentHash("", []models.TemplateLocalization{{Language: "en", SubjectTemplate: "Hi"}})

	active := func() uint {
		t.Helper()
		got, err := templates.FindByID(tmpl.ID)
		if err != nil || got.ActiveVersionID == nil {
			t.Fatalf("find: %v, active %v", err, got)
		}
		return *got.ActiveVersionID
	}

	if err := templates.ActivateVersion(tmpl.ID, v1.ID, userID, v1.ContentHash); !errors.Is(err, ErrActiveVersionChanged) {
		t.Fatalf("expected a hash with no active version: %v", err)
	}
	if err := templates.ActivateVersion(tmpl.ID, v1.ID, userID, NoActiveVersionHash); err != nil || active() != v1.ID {
		t.Fatalf("activate with none: %v", err)
	}
	if err := templates.ActivateVersion(tmpl.ID, v2.ID, userID, NoActiveVersionHash); !errors.Is(err, ErrActiveVersionChanged) {
		t.Fatalf("none with an active version: %v", err)
	}
	if err := templates.ActivateVersion(tmpl.ID, v2.ID, userID, v2hash); !errors.Is(err, ErrActiveVersionChanged) || active() != v1.ID {
		t.Fatalf("stale hash: %v", err)
	}
	if err := templates.ActivateVersion(tmpl.ID, v2.ID, userID, v1.ContentHash); err != nil || active() != v2.ID {
		t.Fatalf("matching hash: %v", err)
	}
	if err := templates.ActivateVersion(tmpl.ID, v1.ID, userID, ""); err != nil || active() != v1.ID {
		t.Fatalf("unguarded: %v", err)
	}
}
