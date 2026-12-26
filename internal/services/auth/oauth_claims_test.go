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

package auth

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/coreos/go-oidc/v3/oidc/oidctest"
	"github.com/goposta/posta/internal/models"
)

func TestExchangeCodeReadsEmailVerified(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	var idClaims, userInfo string
	keys := &oidctest.Server{PublicKeys: []oidctest.PublicKey{{PublicKey: key.Public(), KeyID: "k", Algorithm: oidc.RS256}}}
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	defer srv.Close()
	keys.SetIssuer(srv.URL)
	mux.Handle("/", keys)
	mux.HandleFunc("/token", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		payload := fmt.Sprintf(`{"iss":%q,"aud":"c","sub":"s1","exp":%d%s}`, srv.URL, time.Now().Add(time.Hour).Unix(), idClaims)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"access_token": "t", "token_type": "Bearer", "id_token": oidctest.SignIDToken(key, "k", oidc.RS256, payload),
		})
	})
	mux.HandleFunc("/userinfo", func(w http.ResponseWriter, _ *http.Request) { _, _ = fmt.Fprint(w, userInfo) })

	provider := &models.OAuthProvider{
		Type: models.OAuthProviderOIDC, ClientID: "c", ClientSecret: "s", Issuer: srv.URL,
		AuthURL: srv.URL + "/authorize", TokenURL: srv.URL + "/token", UserInfoURL: srv.URL + "/userinfo",
	}
	yes, no := true, false
	for name, tc := range map[string]struct {
		id, userInfo string
		want         *bool
	}{
		"in the ID token":          {`,"email":"a@x.test","email_verified":true`, `{}`, &yes},
		"ID token wins":            {`,"email":"a@x.test","email_verified":false`, `{"sub":"s1","email":"a@x.test","email_verified":true}`, &no},
		"from userinfo":            {`,"email":"a@x.test"`, `{"sub":"s1","email":"a@x.test","email_verified":true}`, &yes},
		"userinfo, other subject":  {`,"email":"a@x.test"`, `{"sub":"s2","email":"a@x.test","email_verified":true}`, nil},
		"userinfo, other address":  {`,"email":"a@x.test"`, `{"sub":"s1","email":"b@x.test","email_verified":true}`, nil},
		"missing everywhere":       {`,"email":"a@x.test"`, `{"sub":"s1","email":"a@x.test"}`, nil},
		"email only from userinfo": {``, `{"sub":"s1","email":"a@x.test","email_verified":"true"}`, &yes},
	} {
		idClaims, userInfo = tc.id, tc.userInfo
		info, _, err := (&OAuthService{}).ExchangeCode(context.Background(), provider, "code", "http://posta.test/cb")
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if info.Email != "a@x.test" || (info.EmailVerified == nil) != (tc.want == nil) || tc.want != nil && *info.EmailVerified != *tc.want {
			t.Errorf("%s: email = %q, verified = %v", name, info.Email, info.EmailVerified)
		}
	}
}
