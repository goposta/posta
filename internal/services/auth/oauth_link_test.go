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

package auth

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/goposta/posta/internal/models"
	"github.com/goposta/posta/internal/storage/migration"
	"github.com/goposta/posta/internal/storage/repositories"
	"golang.org/x/oauth2"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestFindOrCreateUserLinksOnlyProvenAccounts(t *testing.T) {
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

	provider := &models.OAuthProvider{Name: "link-test", DisplayName: "link-test", Type: models.OAuthProviderOIDC, ClientID: "c", ClientSecret: "s"}
	if err := tx.Create(provider).Error; err != nil {
		t.Fatal(err)
	}
	s := NewOAuthService(repositories.NewOAuthProviderRepository(tx), repositories.NewOAuthAccountRepository(tx), repositories.NewUserRepository(tx))
	now, yes := time.Now(), true

	for _, tc := range []struct {
		email    string
		verified *time.Time
		unproven bool
	}{
		{"squatted@link.test", nil, true},
		{"auto-verified@link.test", &now, true},
		{"admin-created@link.test", nil, false},
		{"confirmed@link.test", &now, false},
	} {
		user := &models.User{Name: "u", Email: tc.email, PasswordHash: "x", EmailVerifiedAt: tc.verified, EmailUnproven: tc.unproven}
		if err := tx.Create(user).Error; err != nil {
			t.Fatal(err)
		}
		got, _, err := s.FindOrCreateUser(provider, &OAuthUserInfo{Sub: tc.email, Email: tc.email, EmailVerified: &yes}, &oauth2.Token{})
		var links int64
		tx.Model(&models.OAuthAccount{}).Where("user_id = ?", user.ID).Count(&links)
		if tc.unproven {
			if !errors.Is(err, ErrEmailUnproven) || links != 0 {
				t.Errorf("%s: err = %v, links = %d", tc.email, err, links)
			}
		} else if err != nil || got.ID != user.ID || links != 1 {
			t.Errorf("%s: err = %v, links = %d", tc.email, err, links)
		}
	}

	no := false
	for i, tc := range []struct {
		claim *bool
		trust bool
		want  bool
	}{
		{&yes, false, true},
		{nil, false, false},
		{nil, true, true},
		{&no, false, false},
		{&no, true, false},
	} {
		provider.TrustEmail = tc.trust
		for _, kind := range []string{"existing", "new"} {
			email := fmt.Sprintf("%s-%d@claim.test", kind, i)
			if kind == "existing" {
				if err := tx.Create(&models.User{Name: "u", Email: email, PasswordHash: "x", EmailVerifiedAt: &now}).Error; err != nil {
					t.Fatal(err)
				}
			}
			_, _, err := s.FindOrCreateUser(provider, &OAuthUserInfo{Sub: email, Email: email, EmailVerified: tc.claim}, &oauth2.Token{})
			if tc.want && err != nil || !tc.want && !errors.Is(err, ErrEmailUnverified) {
				t.Errorf("case %d %s: err = %v, want accepted %v", i, kind, err, tc.want)
			}
		}
	}

	// A link made earlier is matched by subject, so a missing claim must not lock its user out.
	provider.TrustEmail = false
	if _, _, err := s.FindOrCreateUser(provider, &OAuthUserInfo{Sub: "confirmed@link.test", Email: "confirmed@link.test"}, &oauth2.Token{}); err != nil {
		t.Errorf("linked user refused: %v", err)
	}
}

func TestClaimBool(t *testing.T) {
	for in, want := range map[string]bool{`true`: true, `"true"`: true, `false`: false, `"false"`: false, `1`: false} {
		var c struct {
			V *claimBool `json:"v"`
		}
		if err := json.Unmarshal([]byte(`{"v":`+in+`}`), &c); err != nil || c.V == nil || bool(*c.V) != want {
			t.Errorf("%s: %v, %v", in, c.V, err)
		}
	}
}
