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

import (
	"errors"
	"fmt"
	"strings"
)

const MaxContentIDLength = 255

// NormalizeContentID strips the surrounding whitespace and angle brackets of a Content-ID.
func NormalizeContentID(id string) string {
	id = strings.TrimSpace(id)
	if len(id) >= 2 && id[0] == '<' && id[len(id)-1] == '>' {
		id = strings.TrimSpace(id[1 : len(id)-1])
	}
	return id
}

// CheckContentID explains why a normalized id cannot go into a Content-ID header.
func CheckContentID(id string) error {
	if id == "" {
		return errors.New("content_id is empty")
	}
	if len(id) > MaxContentIDLength {
		return fmt.Errorf("content_id is longer than %d characters", MaxContentIDLength)
	}
	for i := 0; i < len(id); i++ {
		// Printable ASCII only, so the value can never break out of its MIME header.
		if c := id[i]; c <= ' ' || c > '~' || c == '<' || c == '>' {
			return fmt.Errorf("content_id %q may only contain printable ASCII without spaces or angle brackets", id)
		}
	}
	return nil
}
