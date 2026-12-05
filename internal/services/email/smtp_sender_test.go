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
	"bufio"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"regexp"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/goposta/posta/internal/models"
	"github.com/goposta/posta/internal/netguard"
)

func TestSmtpReply(t *testing.T) {
	// A *textproto.Error wrapped the way the net/smtp client surfaces a 550.
	rcptErr := fmt.Errorf("SMTP RCPT TO failed: %w", &textproto.Error{
		Code: 550,
		Msg:  "5.1.1 <dev-6@jkaninda.dev>: Recipient address rejected: User unknown",
	})
	code, msg := smtpReply(rcptErr)
	if code != 550 {
		t.Fatalf("smtpReply code = %d, want 550", code)
	}
	if msg == "" {
		t.Fatalf("smtpReply msg is empty, want server text")
	}

	// A plain connection error carries no SMTP reply code.
	if code, _ := smtpReply(errors.New("dial tcp: connection refused")); code != 0 {
		t.Fatalf("smtpReply code = %d for non-SMTP error, want 0", code)
	}
}

func TestSendErrorPermanent(t *testing.T) {
	cases := []struct {
		code int
		want bool
	}{
		{550, true},
		{551, true},
		{554, true},
		{450, false}, // transient
		{421, false}, // transient
		{0, false},   // connection-level
		{250, false},
	}
	for _, c := range cases {
		se := &SendError{Code: c.code, Err: errors.New("x")}
		if got := se.Permanent(); got != c.want {
			t.Errorf("SendError{Code:%d}.Permanent() = %v, want %v", c.code, got, c.want)
		}
	}
}

func TestWrapSendError(t *testing.T) {
	orig := fmt.Errorf("SMTP RCPT TO failed: %w", &textproto.Error{Code: 550, Msg: "5.1.1 rejected"})
	err := wrapSendError("RCPT TO", "user@example.com", orig)

	var se *SendError
	if !errors.As(err, &se) {
		t.Fatalf("wrapSendError result is not a *SendError")
	}
	if se.Stage != "RCPT TO" || se.Recipient != "user@example.com" || se.Code != 550 {
		t.Fatalf("unexpected SendError: %+v", se)
	}
	if !se.Permanent() {
		t.Fatalf("550 should be permanent")
	}
	// Error string must be preserved unchanged for storage/logging.
	if se.Error() != orig.Error() {
		t.Fatalf("Error() = %q, want %q", se.Error(), orig.Error())
	}
}

func TestAuthPrefersPlainWhenOffered(t *testing.T) {
	a := newAuth("mail.example.com", "user", "secret")
	mech, _, err := a.Start(&smtp.ServerInfo{Name: "mail.example.com", TLS: true, Auth: []string{"LOGIN", "PLAIN"}})
	if err != nil || mech != "PLAIN" {
		t.Fatalf("mech=%q err=%v, want PLAIN", mech, err)
	}
}

func TestAuthFallsBackToPlainWhenNothingAdvertised(t *testing.T) {
	a := newAuth("mail.example.com", "user", "secret")
	mech, _, err := a.Start(&smtp.ServerInfo{Name: "mail.example.com", TLS: true})
	if err != nil || mech != "PLAIN" {
		t.Fatalf("mech=%q err=%v, want PLAIN", mech, err)
	}
}

func TestAuthUsesLoginWhenPlainNotOffered(t *testing.T) {
	a := newAuth("smtp.office365.com", "user", "secret")
	mech, _, err := a.Start(&smtp.ServerInfo{Name: "smtp.office365.com", TLS: true, Auth: []string{"LOGIN", "XOAUTH2"}})
	if err != nil || mech != "LOGIN" {
		t.Fatalf("mech=%q err=%v, want LOGIN", mech, err)
	}
	if got, _ := a.Next([]byte("Username:"), true); string(got) != "user" {
		t.Fatalf("username challenge answered with %q", got)
	}
	if got, _ := a.Next([]byte("Password:"), true); string(got) != "secret" {
		t.Fatalf("password challenge answered with %q", got)
	}
	if _, err := a.Next([]byte("Nonce:"), true); err == nil {
		t.Fatal("unexpected challenge must fail")
	}
}

func TestAuthLoginRefusesUnencryptedConnection(t *testing.T) {
	a := newAuth("smtp.office365.com", "user", "secret")
	if _, _, err := a.Start(&smtp.ServerInfo{Name: "smtp.office365.com", Auth: []string{"LOGIN"}}); err == nil {
		t.Fatal("LOGIN over plaintext must be refused")
	}
}

var messageIDRe = regexp.MustCompile(`^<[^@<>\s]+@[^@<>\s]+>$`)

// Relays may forward without Date or Message-ID, so buildMessage must emit them itself.
func TestBuildMessageAddsDateAndMessageID(t *testing.T) {
	raw := buildMessage(
		"Sender <sender@example.com>", []string{"rcpt@example.com"},
		"subject", "", "body",
		nil, nil, "", "", false,
	)

	msg, err := mail.ReadMessage(strings.NewReader(string(raw)))
	if err != nil {
		t.Fatalf("built message does not parse: %v\n---\n%s", err, raw)
	}

	date, err := msg.Header.Date()
	if err != nil {
		t.Fatalf("Date header missing or unparsable: %v", err)
	}
	if time.Since(date) > time.Minute || time.Until(date) > time.Minute {
		t.Errorf("Date = %v, want within a minute of now", date)
	}

	mid := msg.Header.Get("Message-ID")
	if !messageIDRe.MatchString(mid) {
		t.Fatalf("Message-ID %q is not a well-formed msg-id", mid)
	}
	// The right-hand side must be the sender domain so replies and bounces correlate to it.
	if !strings.HasSuffix(mid, "@example.com>") {
		t.Errorf("Message-ID %q does not use the sender domain", mid)
	}
}

// Caller-supplied Date or Message-ID must not end up duplicated.
func TestBuildMessageKeepsCallerSuppliedDateAndMessageID(t *testing.T) {
	headers := map[string]string{
		"Date":       "Fri, 19 Sep 2026 22:33:25 +0000",
		"Message-ID": "<caller-fixed-id@example.org>",
	}
	raw := buildMessage(
		"sender@example.com", []string{"rcpt@example.com"},
		"subject", "", "body",
		nil, headers, "", "", false,
	)

	if got := strings.Count(string(raw), "\r\nDate:"); got != 1 {
		t.Errorf("found %d Date headers, want exactly 1\n---\n%s", got, raw)
	}
	if got := strings.Count(string(raw), "\r\nMessage-ID:"); got != 1 {
		t.Errorf("found %d Message-ID headers, want exactly 1\n---\n%s", got, raw)
	}

	msg, err := mail.ReadMessage(strings.NewReader(string(raw)))
	if err != nil {
		t.Fatalf("built message does not parse: %v", err)
	}
	if got := msg.Header.Get("Message-ID"); got != "<caller-fixed-id@example.org>" {
		t.Errorf("Message-ID = %q, want the caller-supplied value", got)
	}
}

// Header lookups are case-insensitive: a lowercase "message-id" must also suppress the generated one.
func TestBuildMessageHeaderLookupIsCaseInsensitive(t *testing.T) {
	raw := buildMessage(
		"sender@example.com", []string{"rcpt@example.com"},
		"subject", "", "body",
		nil, map[string]string{"message-id": "<lower@example.com>"}, "", "", false,
	)
	if strings.Count(strings.ToLower(string(raw)), "\r\nmessage-id:") != 1 {
		t.Fatalf("expected exactly one Message-ID header:\n%s", raw)
	}
}

// Back-to-back messages must not share a Message-ID or a multipart boundary.
func TestBuildMessageGeneratesUniqueMessageIDsAndBoundaries(t *testing.T) {
	const layout = "subject"

	var mids []string
	var boundaries []string
	for i := 0; i < 3; i++ {
		raw := buildMessage(
			"sender@example.com", []string{"rcpt@example.com"},
			layout, "<p>hi</p>", "hi", nil, nil, "", "", false,
		)
		msg, err := mail.ReadMessage(strings.NewReader(string(raw)))
		if err != nil {
			t.Fatalf("built message does not parse: %v", err)
		}
		mids = append(mids, msg.Header.Get("Message-ID"))

		_, params, err := mime.ParseMediaType(msg.Header.Get("Content-Type"))
		if err != nil {
			t.Fatalf("ParseMediaType: %v", err)
		}
		boundaries = append(boundaries, params["boundary"])
	}

	seen := map[string]bool{}
	for _, mid := range mids {
		if seen[mid] {
			t.Fatalf("duplicate Message-ID %q across messages", mid)
		}
		seen[mid] = true
	}
	seen = map[string]bool{}
	for _, bd := range boundaries {
		if bd == "" {
			t.Fatal("multipart message is missing a boundary parameter")
		}
		if seen[bd] {
			t.Fatalf("duplicate MIME boundary %q across messages", bd)
		}
		seen[bd] = true
		if strings.HasPrefix(bd, "posta-boundary-abc123") {
			t.Fatalf("boundary %q is the old fixed value", bd)
		}
	}
}

// Members see SMTP replies, but network failures are reduced to their cause, without addresses or ports.
func TestDescribeSMTPError(t *testing.T) {
	reply := fmt.Errorf("SMTP auth failed: %w", &textproto.Error{Code: 535, Msg: "5.7.8 Authentication failed"})
	if got := DescribeSMTPError(reply); got != "SMTP auth failed: 535 5.7.8 Authentication failed" {
		t.Errorf("reply: %q", got)
	}

	dial := fmt.Errorf("SMTP dial failed: %w", &net.OpError{Op: "dial", Net: "tcp",
		Addr: &net.TCPAddr{IP: net.ParseIP("10.0.3.7"), Port: 6379}, Err: syscall.ECONNREFUSED})
	if got := DescribeSMTPError(dial); got != "SMTP dial failed: the connection was refused" {
		t.Errorf("dial: %q", got)
	}
}

// With private addresses blocked, a loopback workspace server is refused but the system server is not.
func TestWorkspaceSMTPNetwork(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			_, _ = c.Write([]byte("220 test ESMTP\r\n"))
			_ = c.Close()
		}
	}()
	port := ln.Addr().(*net.TCPAddr).Port

	SetWorkspaceSMTPNetwork(netguard.Policy{})
	t.Cleanup(func() { SetWorkspaceSMTPNetwork(netguard.Policy{AllowPrivate: true}) })

	ws := uint(1)
	err = NewSMTPSender().TestConnection(&models.SMTPServer{WorkspaceID: &ws, Host: "127.0.0.1", Port: port})
	if !errors.Is(err, netguard.ErrBlocked) {
		t.Fatalf("workspace server: want ErrBlocked, got %v", err)
	}
	if got := DescribeSMTPError(err); strings.ContainsAny(got, "0123456789") {
		t.Errorf("reason leaks the address: %q", got)
	}

	err = NewSMTPSender().TestConnection(&models.SMTPServer{WorkspaceID: &ws, IsSystem: true, Host: "127.0.0.1", Port: port})
	if errors.Is(err, netguard.ErrBlocked) {
		t.Errorf("system server blocked: %v", err)
	}
}

// fakeSMTP accepts one message per connection and answers QUIT with quitReply, or drops the connection when it is empty.
func fakeSMTP(t *testing.T, dataReply, quitReply string) (port int, delivered *int32) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	var count int32
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer func() { _ = c.Close() }()
				r := bufio.NewReader(c)
				reply := func(s string) { _, _ = c.Write([]byte(s + "\r\n")) }
				reply("220 fake ESMTP")
				inData := false
				for {
					line, err := r.ReadString('\n')
					if err != nil {
						return
					}
					line = strings.TrimRight(line, "\r\n")
					if inData {
						if line == "." {
							inData = false
							if strings.HasPrefix(dataReply, "250") {
								atomic.AddInt32(&count, 1)
							}
							reply(dataReply)
						}
						continue
					}
					switch cmd := strings.ToUpper(strings.SplitN(line, " ", 2)[0]); cmd {
					case "EHLO", "HELO":
						reply("250 fake")
					case "DATA":
						inData = true
						reply("354 go ahead")
					case "QUIT":
						if quitReply == "" {
							return
						}
						reply(quitReply)
						return
					default:
						reply("250 ok")
					}
				}
			}(c)
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port, &count
}

func TestSendSucceedsWhenQuitFailsAfterAcceptedData(t *testing.T) {
	for name, quit := range map[string]string{
		"QUIT rejected":      "500 not now",
		"connection dropped": "",
		"normal QUIT":        "221 bye",
	} {
		t.Run(name, func(t *testing.T) {
			port, delivered := fakeSMTP(t, "250 queued", quit)
			err := NewSMTPSender().Send(&models.SMTPServer{Host: "127.0.0.1", Port: port, Encryption: models.EncryptionNone},
				"a@test.local", []string{"b@test.local"}, "s", "", "hi", nil, nil, "", "", false)
			if err != nil {
				t.Fatalf("send reported %v after the server accepted the message", err)
			}
			if got := atomic.LoadInt32(delivered); got != 1 {
				t.Fatalf("delivered %d times, want 1", got)
			}
		})
	}
}

func TestSendFailsWhenDataRejected(t *testing.T) {
	port, delivered := fakeSMTP(t, "554 rejected", "221 bye")
	err := NewSMTPSender().Send(&models.SMTPServer{Host: "127.0.0.1", Port: port, Encryption: models.EncryptionNone},
		"a@test.local", []string{"b@test.local"}, "s", "", "hi", nil, nil, "", "", false)
	var se *SendError
	if !errors.As(err, &se) || se.Stage != "DATA" || se.Code != 554 {
		t.Fatalf("want a DATA 554 SendError, got %v", err)
	}
	if atomic.LoadInt32(delivered) != 0 {
		t.Fatal("a rejected message must not count as delivered")
	}
}
