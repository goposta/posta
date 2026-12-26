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

package routes

import (
	"net/http"
	"testing"

	"github.com/goposta/posta/internal/config"
	"github.com/goposta/posta/internal/models"
	"github.com/jkaninda/okapi"
)

func TestInvitationsNeedAVerifiedEmail(t *testing.T) {
	o := okapi.NewTestServer(t)
	r := &Router{app: o.Okapi, cfg: &config.Config{}, v1: o.Group("/api/v1")}
	r.mw.verifiedEmail = func(c *okapi.Context) error { return c.AbortForbidden("email address is not verified") }
	defs := r.workspaceRoutes()

	for _, summary := range []string{"My pending invitations", "Accept invitation", "Accept invitation by ID"} {
		if code := runRouteAs(t, defBySummary(t, defs, summary), models.WorkspaceRoleViewer); code != http.StatusForbidden {
			t.Errorf("%s: status %d, want 403", summary, code)
		}
	}
}
