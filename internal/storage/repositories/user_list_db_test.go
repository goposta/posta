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
	"slices"
	"testing"

	"github.com/goposta/posta/internal/models"
	"github.com/goposta/posta/internal/storage/repositories"
)

func TestFindAllUsersFiltersByRole(t *testing.T) {
	tx := migratedDB(t)
	for name, role := range map[string]models.UserRole{"rolelist-a": models.UserRoleAdmin, "rolelist-b": models.UserRoleUser, "rolelist-c": models.UserRoleUser} {
		if err := tx.Create(&models.User{Name: name, Email: name + "@role.test", PasswordHash: "x", Role: role}).Error; err != nil {
			t.Fatal(err)
		}
	}

	repo := repositories.NewUserRepository(tx)
	for _, tc := range []struct {
		role models.UserRole
		want []string
	}{
		{"", []string{"rolelist-a", "rolelist-b", "rolelist-c"}},
		{models.UserRoleAdmin, []string{"rolelist-a"}},
		{models.UserRoleUser, []string{"rolelist-b", "rolelist-c"}},
	} {
		users, total, err := repo.FindAll("rolelist-", tc.role, 10, 0)
		if err != nil {
			t.Fatal(err)
		}
		got := make([]string, 0, len(users))
		for _, u := range users {
			got = append(got, u.Name)
		}
		slices.Sort(got)
		if !slices.Equal(got, tc.want) || total != int64(len(tc.want)) {
			t.Errorf("role %q: got %v (total %d), want %v", tc.role, got, total, tc.want)
		}
	}
}
