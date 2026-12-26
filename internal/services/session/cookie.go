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

package session

import (
	"net/http"
	"strings"
	"time"

	"github.com/jkaninda/okapi"
)

// CookieName is HttpOnly (no XSS read) and SameSite=Strict (no CSRF); non-browser clients use the Authorization header.
const CookieName = "posta_session"

// ChallengeCookieName identifies a sign-in that still needs its 2FA code; it grants nothing by itself.
const (
	ChallengeCookieName = "posta_2fa"
	challengeCookiePath = "/api/v1/auth/oauth"
)

func SetCookie(c *okapi.Context, token string, ttl time.Duration) {
	writeCookie(c, CookieName, "/", token, ttl)
}

func ClearCookie(c *okapi.Context) { writeCookie(c, CookieName, "/", "", 0) }

func SetChallengeCookie(c *okapi.Context, token string, ttl time.Duration) {
	writeCookie(c, ChallengeCookieName, challengeCookiePath, token, ttl)
}

func ClearChallengeCookie(c *okapi.Context) {
	writeCookie(c, ChallengeCookieName, challengeCookiePath, "", 0)
}

// writeCookie writes the header itself since okapi's SetCookie cannot express SameSite; clearing must reuse the same attributes.
func writeCookie(c *okapi.Context, name, path, value string, ttl time.Duration) {
	maxAge, expires := int(ttl.Seconds()), time.Now().Add(ttl)
	if ttl <= 0 {
		maxAge, expires = -1, time.Unix(0, 0)
	}
	http.SetCookie(c.Response(), &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     path,
		MaxAge:   maxAge,
		Expires:  expires,
		Secure:   isHTTPS(c),
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
	})
}

// isHTTPS must stay false for local http:// dev: browsers drop a Secure cookie on a plain-HTTP origin.
func isHTTPS(c *okapi.Context) bool {
	r := c.Request()
	if r.TLS != nil {
		return true
	}
	return strings.EqualFold(c.Header("X-Forwarded-Proto"), "https")
}
