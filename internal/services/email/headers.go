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
	"strings"
)

var ErrInvalidHeader = errors.New("invalid custom header")

// A tab is legal inside a header value; every other control character is not.
func hasControlChar(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool { return (r < ' ' && r != '\t') || r == 0x7f })
}

// RFC 5322 field names are printable ASCII without a colon.
func validHeaderName(name string) bool {
	return name != "" && !strings.ContainsFunc(name, func(r rune) bool { return r <= ' ' || r > '~' || r == ':' })
}

func validateCustomHeaders(headers map[string]string) error {
	for name, value := range headers {
		if !validHeaderName(name) {
			return fmt.Errorf("%w: %q is not a valid header name", ErrInvalidHeader, name)
		}
		if hasControlChar(value) {
			return fmt.Errorf("%w: the value of %q must not contain line breaks or control characters", ErrInvalidHeader, name)
		}
	}
	return nil
}

// singleLine keeps a value from starting a new header line.
func singleLine(s string) string {
	if !hasControlChar(s) {
		return s
	}
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\n':
			return ' '
		case (r < ' ' && r != '\t') || r == 0x7f:
			return -1
		}
		return r
	}, s)
}

func safeHeaders(headers map[string]string) map[string]string {
	out := make(map[string]string, len(headers))
	for name, value := range headers {
		if validHeaderName(name) {
			out[name] = singleLine(value)
		}
	}
	return out
}
