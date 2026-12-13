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
package inbound

import (
	"bytes"
	"encoding/base64"
	"strings"
	"testing"
)

func TestParseInlineParts(t *testing.T) {
	png := []byte("\x89PNG\r\n\x1a\nfake")
	jpg := []byte("\xff\xd8\xff\xe0fake")
	raw := strings.Join([]string{
		"From: a@example.com",
		"To: b@example.com",
		"Subject: inline",
		"MIME-Version: 1.0",
		`Content-Type: multipart/related; boundary="rel"; type="text/html"`,
		"",
		"--rel",
		"Content-Type: text/html; charset=UTF-8",
		"",
		`<img src="cid:logo@acme"><img src="cid:photo">`,
		"--rel",
		"Content-Type: image/png",
		"Content-Transfer-Encoding: base64",
		"Content-ID: <logo@acme>",
		"",
		base64.StdEncoding.EncodeToString(png),
		"--rel",
		"Content-Type: image/jpeg",
		"Content-Transfer-Encoding: base64",
		"Content-Disposition: inline",
		"Content-ID: photo",
		"",
		base64.StdEncoding.EncodeToString(jpg),
		"--rel",
		`Content-Type: image/gif; name="named.gif"`,
		"Content-Transfer-Encoding: base64",
		`Content-Disposition: inline; filename="named.gif"`,
		"Content-ID: <named>",
		"",
		base64.StdEncoding.EncodeToString([]byte("GIF89a")),
		"--rel--",
		"",
	}, "\r\n")

	p, err := ParseRawEmail([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(p.HTMLBody, "cid:logo@acme") {
		t.Errorf("html body = %q", p.HTMLBody)
	}
	if len(p.Attachments) != 3 {
		t.Fatalf("got %d attachments, want 3 (nameless inline parts must not be dropped)", len(p.Attachments))
	}
	want := []struct{ name, cid, ct string }{
		{"attachment-1.png", "logo@acme", "image/png"},
		{"attachment-2.jpg", "photo", "image/jpeg"},
		{"named.gif", "named", "image/gif"},
	}
	for i, w := range want {
		a := p.Attachments[i]
		if a.Filename != w.name || a.ContentID != w.cid || a.ContentType != w.ct {
			t.Errorf("attachment %d = {%q %q %q}, want {%q %q %q}", i, a.Filename, a.ContentID, a.ContentType, w.name, w.cid, w.ct)
		}
	}
	if !bytes.Equal(p.Attachments[0].Content, png) || !bytes.Equal(p.Attachments[1].Content, jpg) {
		t.Error("inline content not decoded")
	}
}

// A plain text part marked inline is still body text, not an attachment.
func TestParseInlineTextStaysBody(t *testing.T) {
	raw := "From: a@example.com\r\nTo: b@example.com\r\nSubject: x\r\nMIME-Version: 1.0\r\n" +
		"Content-Type: multipart/mixed; boundary=\"m\"\r\n\r\n" +
		"--m\r\nContent-Type: text/plain\r\nContent-Disposition: inline\r\n\r\nhello\r\n--m--\r\n"
	p, err := ParseRawEmail([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if p.TextBody != "hello" || len(p.Attachments) != 0 {
		t.Errorf("text = %q, attachments = %d", p.TextBody, len(p.Attachments))
	}
}
