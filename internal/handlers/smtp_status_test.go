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

package handlers

import (
	"errors"
	"testing"

	"github.com/goposta/posta/internal/models"
)

func TestStatusAfterTest(t *testing.T) {
	failed := errors.New("connection refused")
	tests := []struct {
		current string
		testErr error
		want    string
	}{
		{models.SMTPStatusDisabled, nil, models.SMTPStatusDisabled},
		{models.SMTPStatusDisabled, failed, models.SMTPStatusDisabled},
		{models.SMTPStatusEnabled, nil, models.SMTPStatusEnabled},
		{models.SMTPStatusEnabled, failed, models.SMTPStatusInvalid},
		{models.SMTPStatusInvalid, nil, models.SMTPStatusEnabled},
		{models.SMTPStatusInvalid, failed, models.SMTPStatusInvalid},
	}
	for _, tt := range tests {
		if got := statusAfterTest(tt.current, tt.testErr); got != tt.want {
			t.Errorf("statusAfterTest(%q, %v) = %q, want %q", tt.current, tt.testErr, got, tt.want)
		}
	}
}
