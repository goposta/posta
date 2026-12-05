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
	"testing"
	"time"

	"github.com/goposta/posta/internal/models"
)

type fakeRecorder struct {
	failed    []uint
	succeeded []uint
	outcomes  []string
}

func (f *fakeRecorder) RecordOutcome(id uint, outcome string) error {
	f.outcomes = append(f.outcomes, fmt.Sprintf("%d:%s", id, outcome))
	return nil
}

func (f *fakeRecorder) RecordFailure(id uint, _ string, _ int, _ time.Duration) error {
	f.failed = append(f.failed, id)
	return nil
}

func (f *fakeRecorder) RecordSuccess(id uint) error {
	f.succeeded = append(f.succeeded, id)
	return nil
}

func servers(ids ...uint) []models.SMTPServer {
	out := make([]models.SMTPServer, len(ids))
	for i, id := range ids {
		out[i].ID = id
	}
	return out
}

func sendScript(results map[uint]error, tried *[]uint) func(*models.SMTPServer) error {
	return func(s *models.SMTPServer) error {
		*tried = append(*tried, s.ID)
		return results[s.ID]
	}
}

var (
	errDial    = errors.New("SMTP dial failed: connection refused")
	errRcpt550 = &SendError{Stage: "RCPT TO", Recipient: "a@b.c", Code: 550, Err: errors.New("550 user unknown")}
	errMail421 = &SendError{Stage: "MAIL FROM", Code: 421, Err: errors.New("421 service not available")}
)

func TestSendWithFailoverMovesOnAfterServerFault(t *testing.T) {
	rec := &fakeRecorder{}
	var tried []uint
	used, err := SendWithFailover(rec, servers(1, 2), sendScript(map[uint]error{1: errDial}, &tried))
	if err != nil || used.ID != 2 {
		t.Fatalf("used=%v err=%v, want server 2 and no error", used, err)
	}
	if len(rec.failed) != 1 || rec.failed[0] != 1 || len(rec.succeeded) != 1 || rec.succeeded[0] != 2 {
		t.Fatalf("failed=%v succeeded=%v", rec.failed, rec.succeeded)
	}
	if fmt.Sprint(rec.outcomes) != "[1:faults 2:sent]" {
		t.Fatalf("outcomes=%v", rec.outcomes)
	}
}

func TestSendWithFailoverStopsOnMessageRejection(t *testing.T) {
	rec := &fakeRecorder{}
	var tried []uint
	used, err := SendWithFailover(rec, servers(1, 2), sendScript(map[uint]error{1: errRcpt550}, &tried))
	if !errors.Is(err, errRcpt550) || used.ID != 1 {
		t.Fatalf("used=%v err=%v, want server 1 and the rejection", used, err)
	}
	if len(tried) != 1 || len(rec.failed) != 0 || fmt.Sprint(rec.outcomes) != "[1:rejected]" {
		t.Fatalf("tried=%v failed=%v outcomes=%v, want one rejected attempt and no fault", tried, rec.failed, rec.outcomes)
	}
}

func TestSendWithFailoverTreats421AsServerFault(t *testing.T) {
	rec := &fakeRecorder{}
	var tried []uint
	used, err := SendWithFailover(rec, servers(1, 2), sendScript(map[uint]error{1: errMail421}, &tried))
	if err != nil || used.ID != 2 {
		t.Fatalf("used=%v err=%v, want server 2", used, err)
	}
}

func TestSendWithFailoverSkipsOpenCircuit(t *testing.T) {
	rec := &fakeRecorder{}
	var tried []uint
	candidates := servers(1, 2)
	until := time.Now().Add(time.Minute)
	candidates[0].CircuitOpenUntil = &until
	used, err := SendWithFailover(rec, candidates, sendScript(nil, &tried))
	if err != nil || used.ID != 2 || len(tried) != 1 {
		t.Fatalf("used=%v err=%v tried=%v, want only server 2", used, err, tried)
	}
}

func TestSendWithFailoverRetriesExpiredCircuit(t *testing.T) {
	rec := &fakeRecorder{}
	var tried []uint
	candidates := servers(1)
	past := time.Now().Add(-time.Second)
	candidates[0].CircuitOpenUntil = &past
	if _, err := SendWithFailover(rec, candidates, sendScript(nil, &tried)); err != nil || len(tried) != 1 {
		t.Fatalf("err=%v tried=%v, want one attempt", err, tried)
	}
}

func TestSendWithFailoverAllOpen(t *testing.T) {
	rec := &fakeRecorder{}
	var tried []uint
	candidates := servers(1, 2)
	until := time.Now().Add(time.Minute)
	candidates[0].CircuitOpenUntil = &until
	candidates[1].CircuitOpenUntil = &until
	_, err := SendWithFailover(rec, candidates, sendScript(nil, &tried))
	if !errors.Is(err, ErrSMTPUnavailable) || len(tried) != 0 || len(rec.outcomes) != 0 {
		t.Fatalf("err=%v tried=%v, want ErrSMTPUnavailable and no attempt", err, tried)
	}
}

func TestSendWithFailoverAllFail(t *testing.T) {
	rec := &fakeRecorder{}
	var tried []uint
	used, err := SendWithFailover(rec, servers(1, 2), sendScript(map[uint]error{1: errDial, 2: errDial}, &tried))
	if !errors.Is(err, errDial) || used.ID != 2 || len(rec.failed) != 2 {
		t.Fatalf("used=%v err=%v failed=%v", used, err, rec.failed)
	}
}
