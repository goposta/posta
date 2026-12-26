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

package repositories_test

import (
	"errors"
	"testing"

	"github.com/goposta/posta/internal/models"
	"github.com/goposta/posta/internal/storage/repositories"
)

func TestCheckReferencesRejectsOtherWorkspaces(t *testing.T) {
	tx := migratedDB(t)
	mine, theirs := newFixture(t, tx, "refs-mine"), newFixture(t, tx, "refs-theirs")

	type refs struct{ list, template, version uint }
	seed := func(f fixture, tag string) refs {
		list := &models.SubscriberList{UserID: f.user, WorkspaceID: &f.ws, Name: tag, Type: models.SubscriberListTypeStatic}
		tmpl := &models.Template{UserID: f.user, WorkspaceID: &f.ws, Name: tag, DisplayName: tag}
		for _, row := range []any{list, tmpl} {
			if err := tx.Create(row).Error; err != nil {
				t.Fatalf("create %T: %v", row, err)
			}
		}
		version := &models.TemplateVersion{TemplateID: tmpl.ID, Version: 1}
		if err := tx.Create(version).Error; err != nil {
			t.Fatal(err)
		}
		return refs{list.ID, tmpl.ID, version.ID}
	}
	own, foreign := seed(mine, "refs-own"), seed(theirs, "refs-foreign")

	repo := repositories.NewCampaignRepository(tx)
	for name, tc := range map[string]struct {
		refs refs
		want string
	}{
		"own":              {own, ""},
		"no version":       {refs{own.list, own.template, 0}, ""},
		"foreign list":     {refs{foreign.list, own.template, own.version}, "subscriber list"},
		"foreign template": {refs{own.list, foreign.template, foreign.version}, "template"},
		"foreign version":  {refs{own.list, own.template, foreign.version}, "template version"},
	} {
		c := &models.Campaign{UserID: mine.user, WorkspaceID: &mine.ws, ListID: tc.refs.list, TemplateID: tc.refs.template}
		if tc.refs.version != 0 {
			c.TemplateVersionID = &tc.refs.version
		}
		err := repo.CheckReferences(c)
		var refErr *repositories.CampaignReferenceError
		if tc.want == "" {
			if err != nil {
				t.Errorf("%s: %v", name, err)
			}
		} else if !errors.As(err, &refErr) || refErr.Resource != tc.want {
			t.Errorf("%s: err = %v, want %q not found", name, err, tc.want)
		}
	}
}
