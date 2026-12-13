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
	"errors"

	"github.com/goposta/posta/internal/models"
	"github.com/goposta/posta/internal/storage/repositories"
	"github.com/jkaninda/okapi"
)

type TemplateVersionHandler struct {
	templateRepo   *repositories.TemplateRepository
	versionRepo    *repositories.TemplateVersionRepository
	stylesheetRepo *repositories.StyleSheetRepository
}
type ListVersionsRequest struct {
	TemplateID int `param:"id"`
}
type CreateVersionRequest struct {
	TemplateID int `param:"id"`
	Body       struct {
		StyleSheetID *uint  `json:"stylesheet_id"`
		SampleData   string `json:"sample_data"`
	} `json:"body"`
}
type UpdateVersionRequest struct {
	TemplateID int `param:"id"`
	VersionID  int `param:"versionId"`
	Body       struct {
		StyleSheetID *uint `json:"stylesheet_id"`
	} `json:"body"`
}
type ActivateVersionRequest struct {
	TemplateID         int    `param:"id" doc:"Template ID"`
	VersionID          int    `param:"versionId" doc:"Version ID"`
	ExpectedActiveHash string `query:"expected_active_hash" doc:"Activate only if the active version still has this content_hash (\"none\": only if no version is active); 409 otherwise"`
}
type DeleteVersionRequest struct {
	TemplateID int `param:"id"`
	VersionID  int `param:"versionId"`
}

func NewTemplateVersionHandler(
	templateRepo *repositories.TemplateRepository,
	versionRepo *repositories.TemplateVersionRepository,
	stylesheetRepo *repositories.StyleSheetRepository,
) *TemplateVersionHandler {
	return &TemplateVersionHandler{
		templateRepo:   templateRepo,
		versionRepo:    versionRepo,
		stylesheetRepo: stylesheetRepo,
	}
}

func (h *TemplateVersionHandler) resolveStyleSheetID(scope repositories.ResourceScope, id *uint) (*uint, error) {
	if id == nil || *id == 0 {
		return nil, nil
	}
	if _, err := h.stylesheetRepo.FindByIDInScope(scope, *id); err != nil {
		return nil, err
	}
	return id, nil
}

func (h *TemplateVersionHandler) List(c *okapi.Context, req *ListVersionsRequest) error {
	tmpl, err := h.templateRepo.FindByID(uint(req.TemplateID))
	if err != nil || !ownsResource(c, tmpl.UserID, tmpl.WorkspaceID) {
		return c.AbortNotFound("template not found")
	}

	versions, err := h.versionRepo.FindByTemplateID(tmpl.ID)
	if err != nil {
		return c.AbortInternalServerError("failed to list versions")
	}

	return ok(c, versions)
}

func (h *TemplateVersionHandler) Create(c *okapi.Context, req *CreateVersionRequest) error {
	if err := requireEdit(c); err != nil {
		return c.AbortForbidden("Insufficient workspace permissions", err)
	}
	tmpl, err := h.templateRepo.FindByID(uint(req.TemplateID))
	if err != nil || !ownsResource(c, tmpl.UserID, tmpl.WorkspaceID) {
		return c.AbortNotFound("template not found")
	}

	styleSheetID, err := h.resolveStyleSheetID(getScope(c), req.Body.StyleSheetID)
	if err != nil {
		return c.AbortNotFound("stylesheet not found")
	}

	nextVersion, err := h.versionRepo.NextVersion(tmpl.ID)
	if err != nil {
		return c.AbortInternalServerError("failed to determine next version")
	}

	v := &models.TemplateVersion{
		TemplateID:   tmpl.ID,
		Version:      nextVersion,
		StyleSheetID: styleSheetID,
		SampleData:   req.Body.SampleData,
	}

	if err := h.versionRepo.Create(v); err != nil {
		return c.AbortInternalServerError("failed to create version")
	}
	_ = h.templateRepo.TouchEditor(tmpl.ID, getScope(c).UserID)

	v, _ = h.versionRepo.FindByID(v.ID)
	return created(c, v)
}

func (h *TemplateVersionHandler) Update(c *okapi.Context, req *UpdateVersionRequest) error {
	if err := requireEdit(c); err != nil {
		return c.AbortForbidden("Insufficient workspace permissions", err)
	}
	tmpl, err := h.templateRepo.FindByID(uint(req.TemplateID))
	if err != nil || !ownsResource(c, tmpl.UserID, tmpl.WorkspaceID) {
		return c.AbortNotFound("template not found")
	}

	v, err := h.versionRepo.FindByID(uint(req.VersionID))
	if err != nil || v.TemplateID != tmpl.ID {
		return c.AbortNotFound("version not found")
	}

	styleSheetID, err := h.resolveStyleSheetID(getScope(c), req.Body.StyleSheetID)
	if err != nil {
		return c.AbortNotFound("stylesheet not found")
	}
	v.StyleSheetID = styleSheetID

	if err := h.versionRepo.Update(v); err != nil {
		return c.AbortInternalServerError("failed to update version")
	}
	_ = h.templateRepo.TouchEditor(tmpl.ID, getScope(c).UserID)

	// Reload to get the stylesheet association
	v, _ = h.versionRepo.FindByID(v.ID)
	return ok(c, v)
}

func (h *TemplateVersionHandler) Activate(c *okapi.Context, req *ActivateVersionRequest) error {
	if err := requireEdit(c); err != nil {
		return c.AbortForbidden("Insufficient workspace permissions", err)
	}
	tmpl, err := h.templateRepo.FindByID(uint(req.TemplateID))
	if err != nil || !ownsResource(c, tmpl.UserID, tmpl.WorkspaceID) {
		return c.AbortNotFound("template not found")
	}

	v, err := h.versionRepo.FindByID(uint(req.VersionID))
	if err != nil || v.TemplateID != tmpl.ID {
		return c.AbortNotFound("version not found")
	}

	err = h.templateRepo.ActivateVersion(tmpl.ID, v.ID, getScope(c).UserID, req.ExpectedActiveHash)
	if errors.Is(err, repositories.ErrActiveVersionChanged) {
		return c.AbortConflict("the active version changed since expected_active_hash was read")
	}
	if err != nil {
		return c.AbortInternalServerError("failed to activate version")
	}

	if updated, ferr := h.templateRepo.FindByIDWithActors(tmpl.ID); ferr == nil {
		tmpl = updated
	}

	return ok(c, tmpl)
}

func (h *TemplateVersionHandler) Delete(c *okapi.Context, req *DeleteVersionRequest) error {
	if err := requireEdit(c); err != nil {
		return c.AbortForbidden("Insufficient workspace permissions", err)
	}
	tmpl, err := h.templateRepo.FindByID(uint(req.TemplateID))
	if err != nil || !ownsResource(c, tmpl.UserID, tmpl.WorkspaceID) {
		return c.AbortNotFound("template not found")
	}

	v, err := h.versionRepo.FindByID(uint(req.VersionID))
	if err != nil || v.TemplateID != tmpl.ID {
		return c.AbortNotFound("version not found")
	}

	if tmpl.ActiveVersionID != nil && *tmpl.ActiveVersionID == v.ID {
		return c.AbortBadRequest("cannot delete the active version")
	}

	if err := h.versionRepo.Delete(v.ID); err != nil {
		return c.AbortInternalServerError("failed to delete version")
	}
	_ = h.templateRepo.TouchEditor(tmpl.ID, getScope(c).UserID)

	return noContent(c)
}
