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

package upgrade

import (
	"os"
	"testing"

	"github.com/goposta/posta/internal/models"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestTemplateContentHashBackfill(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_DSN")
	if dsn == "" {
		dsn = "host=localhost user=posta password=posta dbname=posta port=5432 sslmode=disable"
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Skipf("skipping: no test database available: %v", err)
	}
	if err := db.AutoMigrate(&models.User{}, &models.StyleSheet{}, &models.Template{}, &models.TemplateVersion{}, &models.TemplateLocalization{}); err != nil {
		t.Skipf("skipping: cannot migrate test schema: %v", err)
	}
	tx := db.Begin()
	t.Cleanup(func() { tx.Rollback() })

	user := &models.User{Name: "test", Email: "content-hash-backfill@test.local", PasswordHash: "x"}
	if err := tx.Create(user).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}
	ss := &models.StyleSheet{UserID: user.ID, Name: "brand", CSS: "p{}"}
	tmpl := &models.Template{UserID: user.ID, Name: "content-hash-backfill"}
	for _, row := range []any{ss, tmpl} {
		if err := tx.Create(row).Error; err != nil {
			t.Fatalf("create %T: %v", row, err)
		}
	}
	withSheet := &models.TemplateVersion{TemplateID: tmpl.ID, Version: 1, StyleSheetID: &ss.ID}
	bare := &models.TemplateVersion{TemplateID: tmpl.ID, Version: 2}
	for _, v := range []*models.TemplateVersion{withSheet, bare} {
		if err := tx.Create(v).Error; err != nil {
			t.Fatalf("create version: %v", err)
		}
	}
	locs := []models.TemplateLocalization{
		{VersionID: withSheet.ID, Language: "fr", SubjectTemplate: "Bonjour {{name}}", HTMLTemplate: "<p>Bonjour</p>"},
		{VersionID: withSheet.ID, Language: "en", SubjectTemplate: "Hello {{name}}", HTMLTemplate: "<p>Hi {{name}}</p>", TextTemplate: "Hi {{name}}"},
	}
	if err := tx.Create(&locs).Error; err != nil {
		t.Fatalf("create localizations: %v", err)
	}

	if err := applyTemplateContentHash(tx); err != nil {
		t.Fatalf("backfill: %v", err)
	}

	want := map[uint]string{
		withSheet.ID: "v1:2dcfefc7c241951e65ec88cbc67e691c5945f98a58e888296333672998ffae59",
		bare.ID:      "v1:795f95226003ab9e5ef40e00ae0c846ec40f6670b7edd70738f19c9828afe979",
	}
	for id, hash := range want {
		var got string
		if err := tx.Model(&models.TemplateVersion{}).Where("id = ?", id).Pluck("content_hash", &got).Error; err != nil {
			t.Fatalf("read hash: %v", err)
		}
		if got != hash {
			t.Fatalf("version %d hash %s, want %s", id, got, hash)
		}
	}
}
