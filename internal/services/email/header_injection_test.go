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
	"net/mail"
	"strings"
	"testing"

	"github.com/goposta/posta/internal/storage/repositories"
)

func TestValidateCustomHeaders(t *testing.T) {
	bad := map[string]map[string]string{
		"crlf value":    {"X-A": "1\r\nBcc: v@evil.test"},
		"lf value":      {"X-A": "1\nBcc: v@evil.test"},
		"nul value":     {"X-A": "1\x00"},
		"crlf name":     {"X-A: 1\r\nBcc": "v@evil.test"},
		"colon in name": {"X-A:": "1"},
		"space in name": {"X A": "1"},
		"empty name":    {"": "1"},
	}
	for name, h := range bad {
		if err := validateCustomHeaders(h); !errors.Is(err, ErrInvalidHeader) {
			t.Errorf("%s: got %v, want ErrInvalidHeader", name, err)
		}
	}
	if err := validateCustomHeaders(map[string]string{"X-Campaign-ID": "été\t42: ok"}); err != nil {
		t.Errorf("valid header refused: %v", err)
	}
}

func TestFilterCustomHeadersDropsEnvelopeHeaders(t *testing.T) {
	got := filterCustomHeaders(map[string]string{"BCC": "a", "Received": "b", "Return-Path": "c", "Reply-To": "d"})
	if len(got) != 1 || got["Reply-To"] != "d" {
		t.Fatalf("got %v, want only Reply-To", got)
	}
}

func TestValidateEmailAddressRefusesLineBreaks(t *testing.T) {
	if err := validateEmailAddress("b@x.org (c\r\nBcc: v@evil.test)"); err == nil {
		t.Fatal("an address with a line break in its comment was accepted")
	}
	if err := validateEmailAddress("Jonas <b@x.org>"); err != nil {
		t.Fatal(err)
	}
}

func TestResolveUnsubscribeRefusesLineBreaks(t *testing.T) {
	for _, req := range []*SendRequest{
		{ListUnsubscribeURL: "https://x.org/u\r\nBcc: v@evil.test"},
		{Unsubscribe: &Unsubscribe{Mailto: "u@x.org\r\nBcc: v@evil.test"}},
	} {
		if _, err := (&Service{}).resolveUnsubscribe(repositories.ResourceScope{}, req); !errors.Is(err, ErrUnsubscribeInvalid) {
			t.Errorf("got %v, want ErrUnsubscribeInvalid", err)
		}
	}
}

// Emails queued before the API checks, and campaign sender names, are only covered here.
func TestBuildMessageKeepsEveryValueOnItsLine(t *testing.T) {
	const inject = "\r\nBcc: v@evil.test"
	raw := buildMessage("Acme"+inject+" <a@acme.org>", []string{"b@x.org (c" + inject + ")"}, "s"+inject, "", "body", nil,
		map[string]string{"X-A": "1" + inject, "X-B: 1" + inject: "2", "X-C": "kept"},
		"https://x.org/u"+inject, "mailto:u@x.org"+inject, false)
	msg, err := mail.ReadMessage(strings.NewReader(string(raw)))
	if err != nil {
		t.Fatal(err)
	}
	if got := msg.Header.Get("Bcc"); got != "" {
		t.Fatalf("injected Bcc: %q", got)
	}
	if msg.Header.Get("X-C") != "kept" || !strings.HasPrefix(msg.Header.Get("X-A"), "1 ") {
		t.Fatalf("legitimate headers lost: %v", msg.Header)
	}
}
