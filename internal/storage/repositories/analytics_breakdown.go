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
	"regexp"
	"sort"
	"strings"
	"time"
)

const (
	BreakdownByTemplate = "template"
	BreakdownByDomain   = "domain"
	BreakdownBySender   = "sender"
)

var ErrUnknownBreakdown = errors.New("by must be template, domain or sender")

// maxBreakdownRows keeps a workspace with thousands of recipient domains from returning them all.
const maxBreakdownRows = 50

type BreakdownRow struct {
	Key        string `json:"key"`
	Sent       int64  `json:"sent"`
	Failed     int64  `json:"failed"`
	Suppressed int64  `json:"suppressed"`
	Bounced    int64  `json:"bounced"`
	Total      int64  `json:"total"`
	// DeliveryRate and BounceRate are percentages of sent plus failed, as on the rest of the analytics page.
	DeliveryRate float64 `json:"delivery_rate"`
	BounceRate   float64 `json:"bounce_rate"`
}

// WorkspaceBreakdown groups the window's emails by template name, the first recipient's domain or the sender address.
func (r *AnalyticsRepository) WorkspaceBreakdown(workspaceID uint, from, to time.Time, by string, f AnalyticsFilter) ([]BreakdownRow, error) {
	var key string
	switch by {
	case BreakdownByTemplate:
		key = "COALESCE(NULLIF(template_name, ''), '')"
	case BreakdownByDomain:
		// Recipients may be "Name <user@host>", so take what follows the last @ up to an optional closing bracket.
		key = "COALESCE(LOWER(SUBSTRING(recipients[1] FROM '@([^@<>[:space:]]+)>?[[:space:]]*$')), '')"
	case BreakdownBySender:
		key = senderAddressSQL
	default:
		return nil, ErrUnknownBreakdown
	}
	rows := []BreakdownRow{}
	err := f.onEmails(r.db.Table("emails")).
		Select(key+` AS key,
			COUNT(*) FILTER (WHERE status = 'sent') AS sent,
			COUNT(*) FILTER (WHERE status = 'failed') AS failed,
			COUNT(*) FILTER (WHERE status = 'suppressed') AS suppressed,
			COUNT(*) FILTER (WHERE EXISTS (SELECT 1 FROM bounces b WHERE b.email_id = emails.id)) AS bounced,
			COUNT(*) AS total`).
		Where("workspace_id = ? AND created_at >= ? AND created_at <= ?", workspaceID, from, to).
		Group("key").
		Order("total DESC, key ASC").
		Limit(maxBreakdownRows).
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for i := range rows {
		if attempts := rows[i].Sent + rows[i].Failed; attempts > 0 {
			rows[i].DeliveryRate = float64(rows[i].Sent) / float64(attempts) * 100
			rows[i].BounceRate = float64(rows[i].Bounced) / float64(attempts) * 100
		}
	}
	return rows, nil
}

const (
	FailureKindRejected  = "rejected"
	FailureKindTemporary = "temporary"
	FailureKindServer    = "server"
	FailureKindSetup     = "setup"
	FailureKindOther     = "other"
)

type FailureReason struct {
	Reason string `json:"reason"`
	Kind   string `json:"kind" doc:"rejected, temporary, server, setup or other"`
	Count  int64  `json:"count"`
}

// failureScanLimit bounds the distinct messages read; they are mostly the same few errors with different addresses.
const failureScanLimit = 500

// WorkspaceFailureReasons groups the window's failed emails by their error, with addresses masked so one error is one row.
func (r *AnalyticsRepository) WorkspaceFailureReasons(workspaceID uint, from, to time.Time, limit int, f AnalyticsFilter) ([]FailureReason, error) {
	var rows []struct {
		ErrorMessage string
		Count        int64
	}
	err := f.onEmails(r.db.Table("emails")).
		Select("error_message, COUNT(*) AS count").
		Where("workspace_id = ? AND status = 'failed' AND created_at >= ? AND created_at <= ?", workspaceID, from, to).
		Group("error_message").
		Order("count DESC").
		Limit(failureScanLimit).
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	merged := make(map[string]*FailureReason)
	for _, row := range rows {
		reason := NormalizeFailure(row.ErrorMessage)
		fr, ok := merged[reason]
		if !ok {
			fr = &FailureReason{Reason: reason, Kind: ClassifyFailure(reason)}
			merged[reason] = fr
		}
		fr.Count += row.Count
	}
	out := make([]FailureReason, 0, len(merged))
	for _, fr := range merged {
		out = append(out, *fr)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Reason < out[j].Reason
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

var (
	bracketAddress = regexp.MustCompile(`<[^<>\s]*@[^<>\s]*>`)
	bareAddress    = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}`)
	quotedAddress  = regexp.MustCompile(`"<address>"`)
	spaces         = regexp.MustCompile(`\s+`)
)

const maxFailureReasonLength = 200

// NormalizeFailure masks addresses and trims the message, so failures that differ only by recipient group together.
func NormalizeFailure(msg string) string {
	s := bracketAddress.ReplaceAllString(msg, "<address>")
	s = bareAddress.ReplaceAllString(s, "<address>")
	s = quotedAddress.ReplaceAllString(s, "<address>")
	s = strings.TrimSpace(spaces.ReplaceAllString(s, " "))
	if s == "" {
		return "Unknown error"
	}
	if len(s) > maxFailureReasonLength {
		s = strings.TrimSpace(s[:maxFailureReasonLength]) + "…"
	}
	return s
}

var smtpCode = regexp.MustCompile(`\b([245])\d\d\b`)

// ClassifyFailure sorts an error into what the user can do about it: fix the address, wait, fix the server or fix the setup.
func ClassifyFailure(msg string) string {
	lower := strings.ToLower(msg)
	switch {
	case strings.Contains(lower, "no smtp server") || (strings.Contains(lower, "not allowed") && strings.Contains(lower, "sender")):
		return FailureKindSetup
	case strings.Contains(lower, "connection") || strings.Contains(lower, "dial") || strings.Contains(lower, "tls") ||
		strings.Contains(lower, "timeout") || strings.Contains(lower, "authentication") || strings.Contains(lower, "auth "):
		return FailureKindServer
	}
	if m := smtpCode.FindStringSubmatch(msg); m != nil {
		switch m[1] {
		case "5":
			return FailureKindRejected
		case "4":
			if strings.Contains(msg, "421") {
				return FailureKindServer
			}
			return FailureKindTemporary
		}
	}
	return FailureKindOther
}
