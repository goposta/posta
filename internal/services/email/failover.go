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

package email

import (
	"errors"
	"fmt"
	"time"

	"github.com/goposta/posta/internal/models"
	"github.com/goposta/posta/internal/storage/repositories"
)

const (
	// FaultThreshold is how many server faults in a row open a server's circuit.
	FaultThreshold = 3
	// FaultCooldown is how long an open circuit keeps a server out of selection.
	FaultCooldown = 5 * time.Minute
)

// ErrSMTPUnavailable means every eligible server has an open circuit, so nothing was attempted.
var ErrSMTPUnavailable = errors.New("all SMTP servers for this sender are paused after repeated failures")

// FaultRecorder persists the outcome of each attempt for the circuit breaker and the server's statistics.
type FaultRecorder interface {
	RecordFailure(id uint, reason string, threshold int, cooldown time.Duration) error
	RecordSuccess(id uint) error
	RecordOutcome(id uint, outcome string) error
}

// IsServerFault separates a broken server (connection, TLS, auth, 421) from a rejection of this message.
func IsServerFault(err error) bool {
	if err == nil {
		return false
	}
	var se *SendError
	if errors.As(err, &se) {
		return se.Code == 421
	}
	return true
}

// SendWithFailover tries the candidates in order, skipping open circuits and moving on only after a server fault.
func SendWithFailover(rec FaultRecorder, candidates []models.SMTPServer, send func(*models.SMTPServer) error) (*models.SMTPServer, error) {
	now := time.Now()
	var used *models.SMTPServer
	var lastErr error
	for i := range candidates {
		srv := &candidates[i]
		if srv.CircuitOpen(now) {
			continue
		}
		used = srv
		err := send(srv)
		if err == nil {
			_ = rec.RecordSuccess(srv.ID)
			_ = rec.RecordOutcome(srv.ID, repositories.SMTPOutcomeSent)
			return srv, nil
		}
		if !IsServerFault(err) {
			_ = rec.RecordOutcome(srv.ID, repositories.SMTPOutcomeRejected)
			return srv, err
		}
		_ = rec.RecordFailure(srv.ID, DescribeSMTPError(err), FaultThreshold, FaultCooldown)
		_ = rec.RecordOutcome(srv.ID, repositories.SMTPOutcomeFault)
		lastErr = err
	}
	if used == nil {
		if len(candidates) == 0 {
			return nil, ErrSMTPUnavailable
		}
		return &candidates[0], ErrSMTPUnavailable
	}
	if attempted := countAttempted(candidates, now); attempted > 1 {
		return used, fmt.Errorf("all %d SMTP servers failed, last: %w", attempted, lastErr)
	}
	return used, lastErr
}

func countAttempted(candidates []models.SMTPServer, now time.Time) int {
	n := 0
	for i := range candidates {
		if !candidates[i].CircuitOpen(now) {
			n++
		}
	}
	return n
}
