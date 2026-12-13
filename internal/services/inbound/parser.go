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
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/net/html/charset"

	"github.com/goposta/posta/internal/models"
)

const contentTypeTextPlain = "text/plain"

type ParsedAttachment struct {
	Filename    string
	ContentType string
	Content     []byte
	Size        int64
	ContentID   string
}

// ParsedEmail is shared by the SMTP path (ParseRawEmail) and the webhook path (NewParsedFromFields).
type ParsedEmail struct {
	MessageID   string
	From        string
	To          []string
	Cc          []string
	Subject     string
	Date        time.Time
	TextBody    string
	HTMLBody    string
	Headers     map[string]string
	Attachments []ParsedAttachment
	Raw         []byte
}

func ParseRawEmail(raw []byte) (*ParsedEmail, error) {
	msg, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("read message: %w", err)
	}

	p := &ParsedEmail{
		Headers: make(map[string]string),
		Raw:     raw,
	}

	dec := newWordDecoder()
	for k, vs := range msg.Header {
		if len(vs) == 0 {
			continue
		}
		v := vs[0]
		if decoded, derr := dec.DecodeHeader(v); derr == nil {
			v = decoded
		}
		p.Headers[k] = ensureUTF8(v)
	}

	p.MessageID = strings.Trim(p.Headers["Message-Id"], "<>")
	if p.MessageID == "" {
		p.MessageID = strings.Trim(p.Headers["Message-ID"], "<>")
	}
	p.Subject = p.Headers["Subject"]
	p.From = headerAddress(msg.Header.Get("From"))
	p.To = headerAddressList(msg.Header.Get("To"))
	p.Cc = headerAddressList(msg.Header.Get("Cc"))
	if d, err := mail.ParseDate(msg.Header.Get("Date")); err == nil {
		p.Date = d
	} else {
		p.Date = time.Now().UTC()
	}

	contentType := msg.Header.Get("Content-Type")
	if contentType == "" {
		contentType = contentTypeTextPlain
	}
	mediaType, params, err := mime.ParseMediaType(contentType)
	if err != nil {
		mediaType = contentTypeTextPlain
		params = map[string]string{}
	}

	if strings.HasPrefix(mediaType, "multipart/") {
		boundary := params["boundary"]
		if boundary == "" {
			return nil, fmt.Errorf("multipart with no boundary")
		}
		if err := walkMultipart(msg.Body, boundary, msg.Header.Get("Content-Transfer-Encoding"), p); err != nil {
			return nil, err
		}
	} else {
		body, err := readBody(msg.Body, msg.Header.Get("Content-Transfer-Encoding"), params["charset"])
		if err != nil {
			return nil, err
		}
		assignBody(p, mediaType, body)
	}

	return p, nil
}

func walkMultipart(r io.Reader, boundary string, _ string, p *ParsedEmail) error {
	mr := multipart.NewReader(r, boundary)
	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return fmt.Errorf("multipart read: %w", err)
		}

		partCT := part.Header.Get("Content-Type")
		if partCT == "" {
			partCT = contentTypeTextPlain
		}
		partMedia, partParams, perr := mime.ParseMediaType(partCT)
		if perr != nil {
			partMedia = "application/octet-stream"
			partParams = map[string]string{}
		}

		disposition, dispParams, _ := mime.ParseMediaType(part.Header.Get("Content-Disposition"))
		contentID := models.NormalizeContentID(part.Header.Get("Content-ID"))
		isAttachment := disposition == "attachment" || dispParams["filename"] != "" || partParams["name"] != "" ||
			// Inline images often carry neither name, and assignBody keeps only text, so they would be dropped.
			(!strings.HasPrefix(partMedia, "text/") && !strings.HasPrefix(partMedia, "multipart/") && (contentID != "" || disposition == "inline"))

		if strings.HasPrefix(partMedia, "multipart/") {
			nestedBoundary := partParams["boundary"]
			if nestedBoundary != "" {
				if err := walkMultipart(part, nestedBoundary, part.Header.Get("Content-Transfer-Encoding"), p); err != nil {
					_ = part.Close()
					return err
				}
			}
			_ = part.Close()
			continue
		}

		enc := part.Header.Get("Content-Transfer-Encoding")

		if isAttachment {
			raw, rerr := io.ReadAll(part)
			_ = part.Close()
			if rerr != nil {
				return fmt.Errorf("read attachment: %w", rerr)
			}
			decoded, derr := decodeTransfer(raw, enc)
			if derr != nil {
				return fmt.Errorf("decode attachment: %w", derr)
			}
			filename := decodeHeaderValue(dispParams["filename"])
			if filename == "" {
				filename = decodeHeaderValue(partParams["name"])
			}
			if filename == "" {
				filename = generatedFilename(len(p.Attachments)+1, partMedia)
			}
			p.Attachments = append(p.Attachments, ParsedAttachment{
				Filename:    filename,
				ContentType: partMedia,
				Content:     decoded,
				Size:        int64(len(decoded)),
				ContentID:   contentID,
			})
			continue
		}

		body, berr := readBody(part, enc, partParams["charset"])
		_ = part.Close()
		if berr != nil {
			return berr
		}
		assignBody(p, partMedia, body)
	}
}

// generatedFilename names an attachment that arrived without one, since sending requires a filename.
func generatedFilename(n int, mediaType string) string {
	ext := ".bin"
	if exts, _ := mime.ExtensionsByType(mediaType); len(exts) > 0 {
		ext = exts[0]
		// The list is sorted, so prefer the familiar extension (".jpg" over ".jfif").
		_, sub, _ := strings.Cut(mediaType, "/")
		for _, e := range exts {
			if e == "."+sub || e == ".jpg" {
				ext = e
			}
		}
	}
	return fmt.Sprintf("attachment-%d%s", n, ext)
}

func assignBody(p *ParsedEmail, mediaType, body string) {
	switch {
	case mediaType == contentTypeTextPlain && p.TextBody == "":
		p.TextBody = body
	case mediaType == "text/html" && p.HTMLBody == "":
		p.HTMLBody = body
	case mediaType == contentTypeTextPlain:
		p.TextBody += "\n" + body
	case mediaType == "text/html":
		p.HTMLBody += "\n" + body
	}
}

func readBody(r io.Reader, encoding, charsetName string) (string, error) {
	raw, err := io.ReadAll(r)
	if err != nil {
		return "", fmt.Errorf("read body: %w", err)
	}
	decoded, err := decodeTransfer(raw, encoding)
	if err != nil {
		return "", err
	}
	return decodeCharset(decoded, charsetName), nil
}

func decodeCharset(b []byte, charsetName string) string {
	if charsetName != "" {
		if enc, _ := charset.Lookup(charsetName); enc != nil {
			if out, err := enc.NewDecoder().Bytes(b); err == nil && utf8.Valid(out) {
				return string(out)
			}
		}
	}
	return ensureUTF8(string(b))
}

func ensureUTF8(s string) string {
	if utf8.ValidString(s) {
		return s
	}
	var sb strings.Builder
	sb.Grow(len(s))
	for i := 0; i < len(s); i++ {
		sb.WriteRune(rune(s[i]))
	}
	return sb.String()
}

func newWordDecoder() *mime.WordDecoder {
	return &mime.WordDecoder{
		CharsetReader: func(label string, input io.Reader) (io.Reader, error) {
			enc, _ := charset.Lookup(label)
			if enc == nil {
				return input, nil
			}
			return enc.NewDecoder().Reader(input), nil
		},
	}
}

func decodeTransfer(raw []byte, encoding string) ([]byte, error) {
	switch strings.ToLower(strings.TrimSpace(encoding)) {
	case "", "7bit", "8bit", "binary":
		return raw, nil
	case "base64":
		clean := bytes.Map(func(r rune) rune {
			if r == '\n' || r == '\r' || r == ' ' || r == '\t' {
				return -1
			}
			return r
		}, raw)
		return base64.StdEncoding.DecodeString(string(clean))
	case "quoted-printable":
		return io.ReadAll(quotedprintable.NewReader(bytes.NewReader(raw)))
	default:
		return raw, nil
	}
}

func decodeHeaderValue(v string) string {
	if v == "" {
		return ""
	}
	dec := newWordDecoder()
	if out, err := dec.DecodeHeader(v); err == nil {
		return ensureUTF8(out)
	}
	return ensureUTF8(v)
}

func headerAddress(v string) string {
	if v == "" {
		return ""
	}
	if addr, err := mail.ParseAddress(v); err == nil {
		return addr.Address
	}
	return v
}

func headerAddressList(v string) []string {
	if v == "" {
		return nil
	}
	addrs, err := mail.ParseAddressList(v)
	if err != nil {
		return nil
	}
	out := make([]string, 0, len(addrs))
	for _, a := range addrs {
		out = append(out, a.Address)
	}
	return out
}
