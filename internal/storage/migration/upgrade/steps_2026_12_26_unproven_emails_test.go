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
	"time"

	"github.com/goposta/posta/internal/models"
	"github.com/goposta/posta/internal/storage/migration"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestUnprovenEmailsBackfill(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_DSN")
	if dsn == "" {
		t.Skip("TEST_DATABASE_DSN not set")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Skipf("no test database: %v", err)
	}
	if err := migration.Run(db); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	tx := db.Begin()
	t.Cleanup(func() { tx.Rollback() })
	if err := tx.Where("key = ?", "registration_enabled").Delete(&models.Setting{}).Error; err != nil {
		t.Fatal(err)
	}

	created := time.Now().Add(-time.Hour)
	soon, later := created.Add(time.Second), created.Add(5*time.Minute)
	ids := map[string]uint{}
	add := func(name string, u models.User) {
		u.Name, u.Email, u.PasswordHash, u.CreatedAt = name, name+"@backfill.test", "x", created
		if err := tx.Create(&u).Error; err != nil {
			t.Fatal(err)
		}
		ids[name] = u.ID
	}
	add("auto-verified", models.User{EmailVerifiedAt: &soon})
	add("clicked-link", models.User{EmailVerifiedAt: &later})
	add("seeded-admin", models.User{EmailVerifiedAt: &soon, Role: models.UserRoleAdmin})
	add("sso", models.User{EmailVerifiedAt: &soon, AuthMethod: "oauth"})
	add("admin-created", models.User{})
	add("registered", models.User{})
	actor := ids["registered"]
	if err := tx.Create(&models.Event{Category: models.EventCategoryUser, Type: "user.registered", ActorID: &actor, Message: "m"}).Error; err != nil {
		t.Fatal(err)
	}

	check := func(want map[string]bool) {
		t.Helper()
		if err := applyUnprovenEmails(tx); err != nil {
			t.Fatal(err)
		}
		for name, id := range ids {
			var u models.User
			if err := tx.First(&u, id).Error; err != nil {
				t.Fatal(err)
			}
			if u.EmailUnproven != want[name] {
				t.Errorf("%s: unproven = %v, want %v", name, u.EmailUnproven, want[name])
			}
		}
	}
	check(map[string]bool{"auto-verified": true, "registered": true})

	if err := tx.Create(&models.Setting{Key: "registration_enabled", Value: "true", Type: models.SettingTypeBool}).Error; err != nil {
		t.Fatal(err)
	}
	check(map[string]bool{"auto-verified": true, "registered": true, "admin-created": true})
}
