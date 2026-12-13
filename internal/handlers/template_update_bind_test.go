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
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jkaninda/okapi"
)

// A default on an optional field would turn "left out" into "reset", wiping sample data on partial updates.
func TestUpdateTemplateRequestKeepsOmittedFieldsNil(t *testing.T) {
	app := okapi.New()

	var got UpdateTemplateRequest
	app.Register(okapi.RouteDefinition{
		Method: http.MethodPut,
		Path:   "/templates/{id}",
		Handler: okapi.H(func(c *okapi.Context, req *UpdateTemplateRequest) error {
			got = *req
			return c.JSON(http.StatusOK, okapi.M{"ok": true})
		}),
	})

	sample := `{"name":"Ada"}`
	for _, tc := range []struct {
		payload    string
		wantSample *string
	}{
		{`{"description":"Receipt after payment"}`, nil},
		{`{"sample_data":"{\"name\":\"Ada\"}"}`, &sample},
	} {
		got = UpdateTemplateRequest{}
		req := httptest.NewRequest(http.MethodPut, "/templates/7", strings.NewReader(tc.payload))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		app.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("%s: expected 200, got %d: %s", tc.payload, rec.Code, rec.Body.String())
		}
		switch {
		case tc.wantSample == nil && got.Body.SampleData != nil:
			t.Errorf("%s: sample_data = %q, want nil", tc.payload, *got.Body.SampleData)
		case tc.wantSample != nil && (got.Body.SampleData == nil || *got.Body.SampleData != *tc.wantSample):
			t.Errorf("%s: sample_data did not bind: %v", tc.payload, got.Body.SampleData)
		}
	}
}
