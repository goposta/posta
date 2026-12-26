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
	"time"

	"github.com/goposta/posta/internal/enterprise"
	"github.com/goposta/posta/internal/models"
	"github.com/goposta/posta/internal/storage/repositories"
	"github.com/jkaninda/okapi"
)

type OAuthAdminHandler struct {
	providerRepo *repositories.OAuthProviderRepository
	ssoRepo      *repositories.WorkspaceSSORepository
	edition      enterprise.EE
}

// CommunityOAuthProviders is the Community allowance; more providers need a Posta Enterprise license.
const CommunityOAuthProviders = 1

// SetEdition gates providers beyond the Community allowance on the license.
func (h *OAuthAdminHandler) SetEdition(ee enterprise.EE) { h.edition = ee }

func NewOAuthAdminHandler(providerRepo *repositories.OAuthProviderRepository, ssoRepo *repositories.WorkspaceSSORepository) *OAuthAdminHandler {
	return &OAuthAdminHandler{providerRepo: providerRepo, ssoRepo: ssoRepo}
}

type CreateOAuthProviderRequest struct {
	Body struct {
		Name           string `json:"name" doc:"The provider's name, as typed: \"Google\" is stored as the identifier google, used in the sign-in URLs, and \"Google\" as display_name. It cannot change later."`
		DisplayName    string `json:"display_name" doc:"Shown on the sign-in button. Defaults to name."`
		Slug           string `json:"slug,omitempty" doc:"Deprecated: the identifier before 0.18, now name."`
		Type           string `json:"type" required:"true"`
		ClientID       string `json:"client_id" required:"true"`
		ClientSecret   string `json:"client_secret" required:"true"`
		Issuer         string `json:"issuer"`
		AuthURL        string `json:"auth_url"`
		TokenURL       string `json:"token_url"`
		UserInfoURL    string `json:"userinfo_url"`
		Scopes         string `json:"scopes"`
		AutoRegister   *bool  `json:"auto_register"`
		TrustEmail     *bool  `json:"trust_email" doc:"Accept emails from a provider that sends no email_verified claim. Only for providers whose users cannot set their own address. An explicit false is still refused."`
		Hidden         *bool  `json:"hidden"`
		AllowedDomains string `json:"allowed_domains"`
	} `json:"body"`
}

type UpdateOAuthProviderRequest struct {
	ID   int `param:"id"`
	Body struct {
		Name           string `json:"name" doc:"A provider's name is in its sign-in URLs and cannot change; only accepted when it is the current one."`
		DisplayName    string `json:"display_name"`
		ClientID       string `json:"client_id"`
		ClientSecret   string `json:"client_secret"`
		Issuer         string `json:"issuer"`
		AuthURL        string `json:"auth_url"`
		TokenURL       string `json:"token_url"`
		UserInfoURL    string `json:"userinfo_url"`
		Scopes         string `json:"scopes"`
		Enabled        *bool  `json:"enabled"`
		Hidden         *bool  `json:"hidden"`
		AutoRegister   *bool  `json:"auto_register"`
		TrustEmail     *bool  `json:"trust_email" doc:"Accept emails from a provider that sends no email_verified claim. Only for providers whose users cannot set their own address. An explicit false is still refused."`
		AllowedDomains string `json:"allowed_domains"`
	} `json:"body"`
}

type DeleteOAuthProviderRequest struct {
	ID int `param:"id"`
}

type OAuthProviderResponse struct {
	ID             uint   `json:"id"`
	DisplayName    string `json:"display_name"`
	Name           string `json:"name"`
	Type           string `json:"type"`
	Issuer         string `json:"issuer"`
	Scopes         string `json:"scopes"`
	Enabled        bool   `json:"enabled"`
	Hidden         bool   `json:"hidden"`
	AutoRegister   bool   `json:"auto_register"`
	TrustEmail     bool   `json:"trust_email"`
	AllowedDomains string `json:"allowed_domains"`
	CreatedAt      string `json:"created_at"`
}

type SetWorkspaceSSORequest struct {
	Body struct {
		ProviderID     uint   `json:"provider_id" required:"true"`
		EnforceSSO     bool   `json:"enforce_sso"`
		AutoProvision  bool   `json:"auto_provision"`
		AllowedDomains string `json:"allowed_domains"`
	} `json:"body"`
}

type WorkspaceSSOResponse struct {
	ProviderID     uint   `json:"provider_id"`
	ProviderName   string `json:"provider_name"`
	EnforceSSO     bool   `json:"enforce_sso"`
	AutoProvision  bool   `json:"auto_provision"`
	AllowedDomains string `json:"allowed_domains"`
}

func (h *OAuthAdminHandler) CreateProvider(c *okapi.Context, req *CreateOAuthProviderRequest) error {
	// Existing providers are kept; only adding one beyond the allowance needs a license.
	n, err := h.providerRepo.Count()
	if err != nil {
		return c.AbortInternalServerError("failed to count providers")
	}
	if n >= CommunityOAuthProviders {
		edition := h.edition
		if edition == nil {
			edition = enterprise.Community()
		}
		if err := edition.RequireMutable(); err != nil {
			return licenseAbort(c, err)
		}
	}
	name, displayName, err := resolveNames(req.Body.Name, req.Body.DisplayName, req.Body.Slug)
	if err != nil {
		return c.AbortBadRequest(err.Error())
	}
	providerType := models.OAuthProviderType(req.Body.Type)
	if providerType != models.OAuthProviderGoogle && providerType != models.OAuthProviderOIDC {
		return c.AbortBadRequest("type must be 'google' or 'oidc'")
	}

	provider := &models.OAuthProvider{
		Name:           name,
		DisplayName:    displayName,
		Type:           providerType,
		ClientID:       req.Body.ClientID,
		ClientSecret:   req.Body.ClientSecret,
		Issuer:         req.Body.Issuer,
		AuthURL:        req.Body.AuthURL,
		TokenURL:       req.Body.TokenURL,
		UserInfoURL:    req.Body.UserInfoURL,
		Scopes:         req.Body.Scopes,
		Enabled:        true,
		AutoRegister:   true,
		AllowedDomains: req.Body.AllowedDomains,
	}
	if req.Body.AutoRegister != nil {
		provider.AutoRegister = *req.Body.AutoRegister
	}
	if req.Body.TrustEmail != nil {
		provider.TrustEmail = *req.Body.TrustEmail
	}
	if req.Body.Hidden != nil {
		provider.Hidden = *req.Body.Hidden
	}
	if provider.Scopes == "" {
		provider.Scopes = "openid email profile"
	}

	if err := h.providerRepo.Create(provider); err != nil {
		return c.AbortConflict("a provider named \"" + name + "\" already exists")
	}

	return created(c, toProviderResponse(provider))
}

func (h *OAuthAdminHandler) ListProviders(c *okapi.Context) error {
	providers, err := h.providerRepo.FindAll()
	if err != nil {
		return c.AbortInternalServerError("failed to list providers")
	}

	var result []OAuthProviderResponse
	for _, p := range providers {
		result = append(result, toProviderResponse(&p))
	}
	return ok(c, result)
}

func (h *OAuthAdminHandler) UpdateProvider(c *okapi.Context, req *UpdateOAuthProviderRequest) error {
	provider, err := h.providerRepo.FindByID(uint(req.ID))
	if err != nil {
		return c.AbortNotFound("provider not found")
	}

	displayName, err := resolveRename(req.Body.Name, req.Body.DisplayName, "", provider.Name, "provider")
	if err != nil {
		return c.AbortBadRequest(err.Error())
	}
	if displayName != "" {
		provider.DisplayName = displayName
	}
	if req.Body.ClientID != "" {
		provider.ClientID = req.Body.ClientID
	}
	if req.Body.ClientSecret != "" {
		provider.ClientSecret = req.Body.ClientSecret
	}
	if req.Body.Issuer != "" {
		provider.Issuer = req.Body.Issuer
	}
	if req.Body.AuthURL != "" {
		provider.AuthURL = req.Body.AuthURL
	}
	if req.Body.TokenURL != "" {
		provider.TokenURL = req.Body.TokenURL
	}
	if req.Body.UserInfoURL != "" {
		provider.UserInfoURL = req.Body.UserInfoURL
	}
	if req.Body.Scopes != "" {
		provider.Scopes = req.Body.Scopes
	}
	if req.Body.AllowedDomains != "" {
		provider.AllowedDomains = req.Body.AllowedDomains
	}
	if req.Body.Enabled != nil {
		provider.Enabled = *req.Body.Enabled
	}
	if req.Body.Hidden != nil {
		provider.Hidden = *req.Body.Hidden
	}
	if req.Body.AutoRegister != nil {
		provider.AutoRegister = *req.Body.AutoRegister
	}
	if req.Body.TrustEmail != nil {
		provider.TrustEmail = *req.Body.TrustEmail
	}
	provider.UpdatedAt = time.Now()

	if err := h.providerRepo.Update(provider); err != nil {
		return c.AbortInternalServerError("failed to update provider")
	}

	return ok(c, toProviderResponse(provider))
}

func (h *OAuthAdminHandler) DeleteProvider(c *okapi.Context, req *DeleteOAuthProviderRequest) error {
	if err := h.providerRepo.Delete(uint(req.ID)); err != nil {
		return c.AbortNotFound("provider not found")
	}
	return noContent(c)
}

func (h *OAuthAdminHandler) GetWorkspaceSSO(c *okapi.Context) error {
	wsID := c.GetInt("workspace_id")
	if wsID == 0 {
		return c.AbortBadRequest("workspace context required")
	}

	config, err := h.ssoRepo.FindByWorkspaceID(uint(wsID))
	if err != nil {
		return ok(c, (*WorkspaceSSOResponse)(nil))
	}

	return ok(c, WorkspaceSSOResponse{
		ProviderID:     config.ProviderID,
		ProviderName:   config.Provider.DisplayName,
		EnforceSSO:     config.EnforceSSO,
		AutoProvision:  config.AutoProvision,
		AllowedDomains: config.AllowedDomains,
	})
}

func (h *OAuthAdminHandler) SetWorkspaceSSO(c *okapi.Context, req *SetWorkspaceSSORequest) error {
	wsID := c.GetInt("workspace_id")
	if wsID == 0 {
		return c.AbortBadRequest("workspace context required")
	}

	config := &models.WorkspaceSSOConfig{
		WorkspaceID:    uint(wsID),
		ProviderID:     req.Body.ProviderID,
		EnforceSSO:     req.Body.EnforceSSO,
		AutoProvision:  req.Body.AutoProvision,
		AllowedDomains: req.Body.AllowedDomains,
	}

	if err := h.ssoRepo.Upsert(config); err != nil {
		return c.AbortInternalServerError("failed to save SSO config")
	}

	return ok(c, okapi.M{"message": "SSO configuration saved"})
}

func (h *OAuthAdminHandler) DeleteWorkspaceSSO(c *okapi.Context) error {
	wsID := c.GetInt("workspace_id")
	if wsID == 0 {
		return c.AbortBadRequest("workspace context required")
	}

	if err := h.ssoRepo.Delete(uint(wsID)); err != nil {
		return c.AbortInternalServerError("failed to delete SSO config")
	}

	return ok(c, okapi.M{"message": "SSO configuration removed"})
}

func toProviderResponse(p *models.OAuthProvider) OAuthProviderResponse {
	return OAuthProviderResponse{
		ID:             p.ID,
		DisplayName:    p.DisplayName,
		Name:           p.Name,
		Type:           string(p.Type),
		Issuer:         p.Issuer,
		Scopes:         p.Scopes,
		Enabled:        p.Enabled,
		Hidden:         p.Hidden,
		AutoRegister:   p.AutoRegister,
		TrustEmail:     p.TrustEmail,
		AllowedDomains: p.AllowedDomains,
		CreatedAt:      p.CreatedAt.Format(time.RFC3339),
	}
}
