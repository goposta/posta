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

package models

import "time"

// SMTPServerDailyStat counts send attempts per server and UTC day, so it outlives email log retention.
type SMTPServerDailyStat struct {
	ID           uint       `json:"-" gorm:"primaryKey"`
	SMTPServerID uint       `json:"smtp_server_id" gorm:"not null;uniqueIndex:idx_smtp_server_daily_stats_server_day"`
	Day          time.Time  `json:"day" gorm:"type:date;not null;uniqueIndex:idx_smtp_server_daily_stats_server_day"`
	Sent         int64      `json:"sent" gorm:"not null;default:0"`
	Rejected     int64      `json:"rejected" gorm:"not null;default:0"`
	Faults       int64      `json:"faults" gorm:"not null;default:0"`
	LastSentAt   *time.Time `json:"last_sent_at"`
}

func (SMTPServerDailyStat) TableName() string { return "smtp_server_daily_stats" }
