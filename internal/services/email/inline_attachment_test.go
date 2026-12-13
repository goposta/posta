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
	"bytes"
	"encoding/base64"
	"io"
	"mime"
	"mime/multipart"
	"net/mail"
	"strings"
	"testing"

	"github.com/goposta/posta/internal/models"
)

var pngBytes = []byte("\x89PNG\r\n\x1a\nfake")

func inlineLogo() models.Attachment {
	return models.Attachment{Filename: "logo.png", ContentType: "image/png", Content: base64.StdEncoding.EncodeToString(pngBytes), ContentID: "logo"}
}

func pdfReport() models.Attachment {
	return models.Attachment{Filename: "report.pdf", ContentType: "application/pdf", Content: base64.StdEncoding.EncodeToString([]byte("%PDF"))}
}

// mimeTree renders the part structure, e.g. multipart/mixed[text/html,application/pdf(attachment)].
func mimeTree(t *testing.T, raw []byte) string {
	t.Helper()
	msg, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("read message: %v", err)
	}
	return partTree(t, msg.Header.Get, msg.Body)
}

func partTree(t *testing.T, get func(string) string, body io.Reader) string {
	t.Helper()
	media, params, err := mime.ParseMediaType(get("Content-Type"))
	if err != nil {
		t.Fatalf("content type %q: %v", get("Content-Type"), err)
	}
	if !strings.HasPrefix(media, "multipart/") {
		desc := media
		if disp, _, _ := mime.ParseMediaType(get("Content-Disposition")); disp != "" {
			desc += "(" + disp
			if cid := get("Content-ID"); cid != "" {
				desc += " " + cid
			}
			desc += ")"
		}
		return desc
	}
	if typ := params["type"]; typ != "" {
		media += ";type=" + typ
	}
	mr := multipart.NewReader(body, params["boundary"])
	var children []string
	for {
		p, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("next part: %v", err)
		}
		children = append(children, partTree(t, p.Header.Get, p))
	}
	return media + "[" + strings.Join(children, ",") + "]"
}

func build(html, text string, atts ...models.Attachment) []byte {
	return buildMessage("sender@example.com", []string{"rcpt@example.com"}, "Inline test", html, text, atts, nil, "", "", false)
}

func TestBuildMessageInlineNesting(t *testing.T) {
	const html = `<p><img src="cid:logo"></p>`
	cases := []struct {
		name, html, text string
		atts             []models.Attachment
		want             string
	}{
		{"inline only", html, "hi", []models.Attachment{inlineLogo()},
			`multipart/related;type=multipart/alternative[multipart/alternative[text/plain,text/html],image/png(inline <logo>)]`},
		{"inline, html only", html, "", []models.Attachment{inlineLogo()},
			`multipart/related;type=text/html[text/html,image/png(inline <logo>)]`},
		{"inline and regular", html, "hi", []models.Attachment{pdfReport(), inlineLogo()},
			`multipart/mixed[multipart/related;type=multipart/alternative[multipart/alternative[text/plain,text/html],image/png(inline <logo>)],application/pdf(attachment)]`},
		{"inline without html", "", "hi", []models.Attachment{inlineLogo()},
			`multipart/mixed[text/plain,image/png(attachment)]`},
		{"no content_id", html, "hi", []models.Attachment{pdfReport()},
			`multipart/mixed[multipart/alternative[text/plain,text/html],application/pdf(attachment)]`},
		{"no attachments", html, "hi", nil,
			`multipart/alternative[text/plain,text/html]`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw := build(tc.html, tc.text, tc.atts...)
			if got := mimeTree(t, raw); got != tc.want {
				t.Errorf("tree =\n  %s\nwant\n  %s", got, tc.want)
			}
			if tc.html != "" && !strings.Contains(string(raw), tc.html) {
				t.Errorf("html body changed")
			}
		})
	}
}

// buildMessage is the last line before the header, so an ID that skipped validation must not land in it.
func TestBuildMessageRejectsUncheckedContentID(t *testing.T) {
	att := inlineLogo()
	att.ContentID = "logo>\r\nBcc: victim@example.com"
	raw := string(build("<p>x</p>", "", att))
	if strings.Contains(raw, "Bcc:") || strings.Contains(raw, "Content-ID") {
		t.Fatalf("unchecked content id reached the headers:\n%s", raw)
	}
}

func TestInlineAttachmentRoundTripKeepsContentID(t *testing.T) {
	p := parseBuilt(t, build(`<img src="cid:logo">`, "hi", inlineLogo(), pdfReport()))
	if len(p.Attachments) != 2 {
		t.Fatalf("got %d attachments, want 2", len(p.Attachments))
	}
	byName := map[string]string{}
	for _, a := range p.Attachments {
		byName[a.Filename] = a.ContentID
		if a.Filename == "logo.png" && !bytes.Equal(a.Content, pngBytes) {
			t.Errorf("inline content changed")
		}
	}
	if byName["logo.png"] != "logo" || byName["report.pdf"] != "" {
		t.Errorf("content ids = %v", byName)
	}
	if !strings.Contains(p.HTMLBody, "cid:logo") {
		t.Errorf("html lost the cid reference: %q", p.HTMLBody)
	}
}

func TestValidateAttachmentsContentID(t *testing.T) {
	with := func(ids ...string) []models.Attachment {
		atts := make([]models.Attachment, 0, len(ids))
		for i, id := range ids {
			a := inlineLogo()
			a.Filename = string(rune('a'+i)) + ".png"
			a.ContentID = id
			atts = append(atts, a)
		}
		normalizeContentIDs(atts)
		return atts
	}
	ok := [][]string{{"logo"}, {"<logo>"}, {"logo@acme.test", "banner.1"}, {"", ""}, {"<>"}}
	for _, ids := range ok {
		if err := ValidateAttachments(with(ids...), 1<<20, 1<<20); err != nil {
			t.Errorf("%q: unexpected error %v", ids, err)
		}
	}
	bad := map[string][]string{
		"used by another": {"logo", "<logo>"},
		"printable ASCII": {"my logo"},
		"angle":           {"lo<go"},
		"longer than":     {strings.Repeat("a", 256)},
		"ASCII":           {"logö"},
	}
	for want, ids := range bad {
		err := ValidateAttachments(with(ids...), 1<<20, 1<<20)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: error = %v, want it to mention %q", ids, err, want)
		}
	}
	atts := with("<logo>")
	if atts[0].ContentID != "logo" {
		t.Errorf("stored as %q, want it without brackets", atts[0].ContentID)
	}
}
