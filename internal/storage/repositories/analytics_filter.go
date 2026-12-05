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
	"strconv"
	"strings"

	"gorm.io/gorm"
)

const (
	SourceAPI      = "api"
	SourceCampaign = "campaign"
	SourceOther    = "other"
)

// senderAddressSQL reads the address out of a sender stored as "Name <user@host>" or as a bare address.
const senderAddressSQL = "LOWER(TRIM(COALESCE(SUBSTRING(emails.sender FROM '<([^<>]+)>'), emails.sender)))"

const campaignEmailSQL = "EXISTS (SELECT 1 FROM campaign_messages cm WHERE cm.email_id = emails.id)"

// maxFilterValues keeps one request from building an unbounded IN list.
const maxFilterValues = 50

var ErrInvalidAnalyticsFilter = errors.New("invalid analytics filter")

// AnalyticsFilter narrows workspace analytics to some servers, templates, senders or sources; values of one field are ORed, fields are ANDed.
type AnalyticsFilter struct {
	ServerIDs []uint
	Templates []string
	Senders   []string
	Sources   []string
}

func (f AnalyticsFilter) Empty() bool {
	return len(f.ServerIDs) == 0 && len(f.Templates) == 0 && len(f.Senders) == 0 && len(f.Sources) == 0
}

// Key is stable for equal filters, for cache keys.
func (f AnalyticsFilter) Key() string {
	ids := make([]string, len(f.ServerIDs))
	for i, id := range f.ServerIDs {
		ids[i] = strconv.FormatUint(uint64(id), 10)
	}
	return strings.Join([]string{strings.Join(ids, ","), strings.Join(f.Templates, ","), strings.Join(f.Senders, ","), strings.Join(f.Sources, ",")}, "|")
}

// ParseAnalyticsFilter reads the comma-separated query values; an unknown source or a non-numeric server ID is an error.
func ParseAnalyticsFilter(servers, templates, senders, sources string) (AnalyticsFilter, error) {
	var f AnalyticsFilter
	for _, s := range commaList(servers) {
		id, err := strconv.ParseUint(s, 10, 32)
		if err != nil || id == 0 {
			return f, errors.Join(ErrInvalidAnalyticsFilter, errors.New("server must be comma-separated SMTP server IDs"))
		}
		f.ServerIDs = append(f.ServerIDs, uint(id))
	}
	f.Templates = commaList(templates)
	for _, s := range commaList(senders) {
		f.Senders = append(f.Senders, strings.ToLower(s))
	}
	for _, s := range commaList(sources) {
		s = strings.ToLower(s)
		if s != SourceAPI && s != SourceCampaign && s != SourceOther {
			return f, errors.Join(ErrInvalidAnalyticsFilter, errors.New("source must be api, campaign or other"))
		}
		f.Sources = append(f.Sources, s)
	}
	if len(f.ServerIDs) > maxFilterValues || len(f.Templates) > maxFilterValues || len(f.Senders) > maxFilterValues {
		return f, errors.Join(ErrInvalidAnalyticsFilter, errors.New("too many filter values"))
	}
	return f, nil
}

func commaList(s string) []string {
	var out []string
	seen := map[string]bool{}
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		if part == "" || seen[part] {
			continue
		}
		seen[part] = true
		out = append(out, part)
	}
	return out
}

// onEmails adds the filter to a query whose rows are emails.
func (f AnalyticsFilter) onEmails(q *gorm.DB) *gorm.DB {
	if len(f.ServerIDs) > 0 {
		q = q.Where("emails.smtp_server_id IN ?", f.ServerIDs)
	}
	if len(f.Templates) > 0 {
		q = q.Where("emails.template_name IN ?", f.Templates)
	}
	if len(f.Senders) > 0 {
		q = q.Where(senderAddressSQL+" IN ?", f.Senders)
	}
	if len(f.Sources) > 0 {
		var conds []string
		for _, s := range f.Sources {
			switch s {
			case SourceCampaign:
				conds = append(conds, campaignEmailSQL)
			case SourceAPI:
				conds = append(conds, "(emails.api_key_id IS NOT NULL AND NOT "+campaignEmailSQL+")")
			case SourceOther:
				conds = append(conds, "(emails.api_key_id IS NULL AND NOT "+campaignEmailSQL+")")
			}
		}
		q = q.Where("(" + strings.Join(conds, " OR ") + ")")
	}
	return q
}

// onBounces limits a bounces query to bounces of emails that match the filter.
func (r *AnalyticsRepository) onBounces(q *gorm.DB, f AnalyticsFilter) *gorm.DB {
	if f.Empty() {
		return q
	}
	return q.Where("bounces.email_id IN (?)", f.onEmails(r.db.Table("emails").Select("emails.id")))
}
