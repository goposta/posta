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

import "gorm.io/gorm"

// applyUnprovenEmails flags self-registered accounts: verified within seconds means automatically, not by a clicked link.
func applyUnprovenEmails(tx *gorm.DB) error {
	return tx.Exec(`
		UPDATE users SET email_unproven = true
		WHERE auth_method = 'password' AND role <> 'admin'
		  AND NOT EXISTS (SELECT 1 FROM o_auth_accounts a WHERE a.user_id = users.id)
		  AND (
			email_verified_at <= created_at + INTERVAL '10 seconds'
			OR (email_verified_at IS NULL AND (
				EXISTS (SELECT 1 FROM events e WHERE e.type = 'user.registered' AND e.actor_id = users.id)
				OR EXISTS (SELECT 1 FROM settings s WHERE s.key = 'registration_enabled' AND s.value = 'true')
			))
		  )`).Error
}
