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
	"fmt"
	"math"
	"math/rand/v2"
	"sort"
	"strings"
	"time"

	"github.com/goposta/posta/internal/models"
	"gorm.io/gorm"
)

var (
	ErrNoSMTPServer     = errors.New("no SMTP server configured")
	ErrSenderNotAllowed = errors.New("no SMTP server allows this sender")
)

type SMTPRepository struct {
	db *gorm.DB
}

func NewSMTPRepository(db *gorm.DB) *SMTPRepository {
	return &SMTPRepository{db: db}
}

func (r *SMTPRepository) Create(server *models.SMTPServer) error {
	return r.db.Create(server).Error
}

func (r *SMTPRepository) Update(server *models.SMTPServer) error {
	return r.db.Save(server).Error
}

func (r *SMTPRepository) Delete(id uint) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("smtp_server_id = ?", id).Delete(&models.SMTPServerDailyStat{}).Error; err != nil {
			return err
		}
		if err := tx.Model(&models.Email{}).Where("smtp_server_id = ?", id).Update("smtp_server_id", nil).Error; err != nil {
			return err
		}
		return tx.Delete(&models.SMTPServer{}, id).Error
	})
}

func (r *SMTPRepository) FindByID(id uint) (*models.SMTPServer, error) {
	var server models.SMTPServer
	if err := r.db.First(&server, id).Error; err != nil {
		return nil, err
	}
	return &server, nil
}

func (r *SMTPRepository) FindByUserID(userID uint, limit, offset int) ([]models.SMTPServer, int64, error) {
	var servers []models.SMTPServer
	var total int64

	r.db.Model(&models.SMTPServer{}).Where("user_id = ? AND workspace_id IS NULL", userID).Count(&total)

	if err := r.db.Where("user_id = ? AND workspace_id IS NULL", userID).
		Order("created_at DESC").
		Limit(limit).Offset(offset).
		Find(&servers).Error; err != nil {
		return nil, 0, err
	}
	return servers, total, nil
}

func (r *SMTPRepository) FindAllWithRetries() ([]models.SMTPServer, error) {
	var servers []models.SMTPServer
	if err := r.db.Where("max_retries > 0 AND status = ?", models.SMTPStatusEnabled).Find(&servers).Error; err != nil {
		return nil, err
	}
	return servers, nil
}

func (r *SMTPRepository) FindByWorkspaceID(workspaceID uint, limit, offset int) ([]models.SMTPServer, int64, error) {
	var servers []models.SMTPServer
	var total int64

	r.db.Model(&models.SMTPServer{}).Where("workspace_id = ?", workspaceID).Count(&total)

	if err := r.db.Where("workspace_id = ?", workspaceID).
		Order("created_at DESC").
		Limit(limit).Offset(offset).
		Find(&servers).Error; err != nil {
		return nil, 0, err
	}
	return servers, total, nil
}

func (r *SMTPRepository) FindByScope(scope ResourceScope, limit, offset int) ([]models.SMTPServer, int64, error) {
	var items []models.SMTPServer
	var total int64

	ApplyScope(r.db.Model(&models.SMTPServer{}), scope).Count(&total)

	if err := ApplyScope(r.db, scope).
		Order("created_at DESC").
		Limit(limit).Offset(offset).
		Find(&items).Error; err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// FindForSender returns the highest-ranked server for sender, without weighting, whatever its circuit state.
func (r *SMTPRepository) FindForSender(userID uint, workspaceID *uint, sender string) (*models.SMTPServer, error) {
	servers, err := r.FindEnabled(userID, workspaceID)
	if err != nil {
		return nil, err
	}
	ranked, err := RankSMTPServersForSender(servers, sender)
	if err != nil {
		return nil, err
	}
	return &ranked[0], nil
}

// FindCandidatesForSender returns the enabled servers that may send as sender, in the order to try them for one email.
func (r *SMTPRepository) FindCandidatesForSender(userID uint, workspaceID *uint, sender string) ([]models.SMTPServer, error) {
	servers, err := r.FindEnabled(userID, workspaceID)
	if err != nil {
		return nil, err
	}
	ranked, err := RankSMTPServersForSender(servers, sender)
	if err != nil {
		return nil, err
	}
	return WeightSMTPServers(ranked, rand.Float64), nil
}

// FindEnabled returns the enabled servers of the workspace, or the user's own servers when workspaceID is nil.
func (r *SMTPRepository) FindEnabled(userID uint, workspaceID *uint) ([]models.SMTPServer, error) {
	q := r.db.Where("status = ?", models.SMTPStatusEnabled)
	if workspaceID != nil {
		q = q.Where("workspace_id = ?", *workspaceID)
	} else {
		q = q.Where("user_id = ? AND workspace_id IS NULL", userID)
	}
	var servers []models.SMTPServer
	if err := q.Order("id").Find(&servers).Error; err != nil {
		return nil, err
	}
	return servers, nil
}

// RankSMTPServersForSender puts servers that list sender before those with no allowed emails, each by priority then ID, and drops the rest.
func RankSMTPServersForSender(servers []models.SMTPServer, sender string) ([]models.SMTPServer, error) {
	if len(servers) == 0 {
		return nil, ErrNoSMTPServer
	}
	sender = strings.ToLower(strings.TrimSpace(sender))
	var listed, catchAll []models.SMTPServer
	for _, srv := range servers {
		if len(srv.AllowedEmails) == 0 {
			catchAll = append(catchAll, srv)
			continue
		}
		for _, e := range srv.AllowedEmails {
			if strings.ToLower(strings.TrimSpace(e)) == sender {
				listed = append(listed, srv)
				break
			}
		}
	}
	byPriority := func(group []models.SMTPServer) {
		sort.SliceStable(group, func(i, j int) bool {
			if group[i].Priority != group[j].Priority {
				return group[i].Priority < group[j].Priority
			}
			return group[i].ID < group[j].ID
		})
	}
	byPriority(listed)
	byPriority(catchAll)
	ranked := append(listed, catchAll...)
	if len(ranked) == 0 {
		return nil, ErrSenderNotAllowed
	}
	return ranked, nil
}

// WeightSMTPServers reorders each run of servers sharing a sender tier and priority by weighted random draw.
func WeightSMTPServers(ranked []models.SMTPServer, random func() float64) []models.SMTPServer {
	out := make([]models.SMTPServer, len(ranked))
	copy(out, ranked)
	for start := 0; start < len(out); {
		end := start + 1
		for end < len(out) && sameTier(out[start], out[end]) {
			end++
		}
		if end-start > 1 {
			weightedShuffle(out[start:end], random)
		}
		start = end
	}
	return out
}

// sameTier relies on RankSMTPServersForSender: catch-alls come after every listed server, so only the list's emptiness matters.
func sameTier(a, b models.SMTPServer) bool {
	return a.Priority == b.Priority && (len(a.AllowedEmails) == 0) == (len(b.AllowedEmails) == 0)
}

// weightedShuffle is Efraimidis-Spirakis sampling: sorting by u^(1/w) draws each server with probability weight/total.
func weightedShuffle(group []models.SMTPServer, random func() float64) {
	keys := make(map[uint]float64, len(group))
	for _, s := range group {
		w := s.Weight
		if w < 1 {
			w = 1
		}
		keys[s.ID] = math.Pow(random(), 1/float64(w))
	}
	sort.SliceStable(group, func(i, j int) bool { return keys[group[i].ID] > keys[group[j].ID] })
}

// RecordFailure counts a server-level fault and opens the circuit once threshold faults have come in a row.
func (r *SMTPRepository) RecordFailure(id uint, reason string, threshold int, cooldown time.Duration) error {
	now := time.Now()
	return r.db.Model(&models.SMTPServer{}).Where("id = ?", id).Updates(map[string]any{
		"consecutive_failures": gorm.Expr("consecutive_failures + 1"),
		"last_failure_at":      now,
		"last_failure_error":   reason,
		"circuit_open_until": gorm.Expr(
			"CASE WHEN consecutive_failures + 1 >= ? THEN ?::timestamptz ELSE circuit_open_until END",
			threshold, now.Add(cooldown),
		),
	}).Error
}

// RecordSuccess closes the circuit; the filter skips the write on the common healthy path.
func (r *SMTPRepository) RecordSuccess(id uint) error {
	return r.db.Model(&models.SMTPServer{}).
		Where("id = ? AND (consecutive_failures > 0 OR circuit_open_until IS NOT NULL)", id).
		Updates(map[string]any{"consecutive_failures": 0, "circuit_open_until": nil}).Error
}

// SMTP send outcomes counted in smtp_server_daily_stats; the values are column names.
const (
	SMTPOutcomeSent     = "sent"
	SMTPOutcomeRejected = "rejected"
	SMTPOutcomeFault    = "faults"
)

// RecordOutcome adds one attempt to today's UTC counters of the server.
func (r *SMTPRepository) RecordOutcome(id uint, outcome string) error {
	switch outcome {
	case SMTPOutcomeSent, SMTPOutcomeRejected, SMTPOutcomeFault:
	default:
		return fmt.Errorf("unknown SMTP outcome %q", outcome)
	}
	now := time.Now().UTC()
	var lastSent any
	if outcome == SMTPOutcomeSent {
		lastSent = now
	}
	return r.db.Exec(
		"INSERT INTO smtp_server_daily_stats (smtp_server_id, day, "+outcome+", last_sent_at) VALUES (?, ?, 1, ?) "+
			"ON CONFLICT (smtp_server_id, day) DO UPDATE SET "+outcome+" = smtp_server_daily_stats."+outcome+" + 1, "+
			"last_sent_at = COALESCE(EXCLUDED.last_sent_at, smtp_server_daily_stats.last_sent_at)",
		id, utcDay(now).Format("2006-01-02"), lastSent,
	).Error
}

type SMTPServerTotals struct {
	SMTPServerID uint       `json:"smtp_server_id"`
	Sent         int64      `json:"sent"`
	Rejected     int64      `json:"rejected"`
	Faults       int64      `json:"faults"`
	SuccessRate  float64    `json:"success_rate"`
	LastSentAt   *time.Time `json:"last_sent_at"`
}

type SMTPServerDailyCount struct {
	Date     string `json:"date"`
	Sent     int64  `json:"sent"`
	Rejected int64  `json:"rejected"`
	Faults   int64  `json:"faults"`
}

type SMTPServerStats struct {
	SMTPServerTotals
	From  string                 `json:"from"`
	To    string                 `json:"to"`
	Daily []SMTPServerDailyCount `json:"daily"`
}

// finish sets the success rate as sent over all attempts, 0 when there were none.
func (t *SMTPServerTotals) finish() {
	if attempts := t.Sent + t.Rejected + t.Faults; attempts > 0 {
		t.SuccessRate = float64(t.Sent) / float64(attempts)
	}
}

// StatsByScope returns the totals since from for every server in scope, including servers without attempts.
func (r *SMTPRepository) StatsByScope(scope ResourceScope, from time.Time) ([]SMTPServerTotals, error) {
	ids := ApplyScope(r.db.Model(&models.SMTPServer{}), scope).Select("id")
	var rows []SMTPServerTotals
	if err := r.db.Model(&models.SMTPServerDailyStat{}).
		Select("smtp_server_id, SUM(sent) AS sent, SUM(rejected) AS rejected, SUM(faults) AS faults, MAX(last_sent_at) AS last_sent_at").
		Where("smtp_server_id IN (?) AND day >= ?", ids, utcDay(from).Format("2006-01-02")).
		Group("smtp_server_id").
		Scan(&rows).Error; err != nil {
		return nil, err
	}
	byID := make(map[uint]SMTPServerTotals, len(rows))
	for _, row := range rows {
		byID[row.SMTPServerID] = row
	}
	var allIDs []uint
	if err := ApplyScope(r.db.Model(&models.SMTPServer{}), scope).Order("id").Pluck("id", &allIDs).Error; err != nil {
		return nil, err
	}
	out := make([]SMTPServerTotals, 0, len(allIDs))
	for _, id := range allIDs {
		t := byID[id]
		t.SMTPServerID = id
		t.finish()
		out = append(out, t)
	}
	return out, nil
}

// Stats returns the server's totals and a gapless daily series for the UTC days from..to.
func (r *SMTPRepository) Stats(serverID uint, from, to time.Time) (*SMTPServerStats, error) {
	var rows []models.SMTPServerDailyStat
	if err := r.db.Where("smtp_server_id = ? AND day >= ? AND day <= ?", serverID,
		utcDay(from).Format("2006-01-02"), utcDay(to).Format("2006-01-02")).
		Order("day").Find(&rows).Error; err != nil {
		return nil, err
	}
	return buildSMTPServerStats(serverID, rows, from, to), nil
}

func buildSMTPServerStats(serverID uint, rows []models.SMTPServerDailyStat, from, to time.Time) *SMTPServerStats {
	keys := dayKeys(from, to)
	byDay := make(map[string]models.SMTPServerDailyStat, len(rows))
	for _, row := range rows {
		byDay[row.Day.Format("2006-01-02")] = row
	}
	stats := &SMTPServerStats{
		SMTPServerTotals: SMTPServerTotals{SMTPServerID: serverID},
		Daily:            make([]SMTPServerDailyCount, 0, len(keys)),
	}
	if len(keys) > 0 {
		stats.From, stats.To = keys[0], keys[len(keys)-1]
	}
	for _, key := range keys {
		row := byDay[key]
		stats.Daily = append(stats.Daily, SMTPServerDailyCount{Date: key, Sent: row.Sent, Rejected: row.Rejected, Faults: row.Faults})
		stats.Sent += row.Sent
		stats.Rejected += row.Rejected
		stats.Faults += row.Faults
		if row.LastSentAt != nil && (stats.LastSentAt == nil || row.LastSentAt.After(*stats.LastSentAt)) {
			stats.LastSentAt = row.LastSentAt
		}
	}
	stats.finish()
	return stats
}

// FindSystem ignores status: a dashboard toggle must not lock operators out of password resets and security alerts.
func (r *SMTPRepository) FindSystem() (*models.SMTPServer, error) {
	var server models.SMTPServer
	if err := r.db.Where("is_system = ?", true).Order("id").First(&server).Error; err != nil {
		return nil, err
	}
	return &server, nil
}

func (r *SMTPRepository) SetStatus(id uint, status, validationError string) error {
	return r.db.Model(&models.SMTPServer{}).Where("id = ?", id).Updates(map[string]interface{}{
		"status":           status,
		"validation_error": validationError,
		"validated_at":     gorm.Expr("NOW()"),
	}).Error
}
