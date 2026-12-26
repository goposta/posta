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
	"fmt"
	"strings"
	"time"

	"github.com/goposta/posta/internal/models"
	"github.com/goposta/posta/internal/services/audit"
	"github.com/goposta/posta/internal/services/email"
	"github.com/goposta/posta/internal/storage/repositories"
	"github.com/jkaninda/okapi"
	"gorm.io/gorm"
)

type SMTPHandler struct {
	repo       *repositories.SMTPRepository
	domainRepo *repositories.DomainRepository
	sender     *email.SMTPSender
	audit      *audit.Logger
	quota      QuotaChecker
	db         *gorm.DB
}
type CreateSMTPRequest struct {
	Body struct {
		Name          string   `json:"name" maxLength:"100" doc:"Optional label shown instead of the host"`
		Host          string   `json:"host" required:"true"`
		Port          int      `json:"port" required:"true"`
		Username      string   `json:"username"`
		Password      string   `json:"password"`
		Encryption    string   `json:"encryption"`
		MaxRetries    int      `json:"max_retries"`
		AllowedEmails []string `json:"allowed_emails"`
		Priority      int      `json:"priority" doc:"Lower is tried first, like MX records (0-1000, default 0)"`
		Weight        int      `json:"weight" doc:"Share of traffic among servers of the same priority (1-100, default 1)"`
	} `json:"body"`
}
type UpdateSMTPRequest struct {
	ID   int `param:"id"`
	Body struct {
		Name          *string   `json:"name" doc:"Optional label shown instead of the host; empty clears it"`
		Host          string    `json:"host"`
		Port          int       `json:"port"`
		Username      string    `json:"username"`
		Password      string    `json:"password" doc:"Empty keeps the stored one; required again when host, port or encryption changes"`
		Encryption    string    `json:"encryption"`
		MaxRetries    *int      `json:"max_retries"`
		AllowedEmails *[]string `json:"allowed_emails"`
		Priority      *int      `json:"priority" doc:"Lower is tried first, like MX records (0-1000)"`
		Weight        *int      `json:"weight" doc:"Share of traffic among servers of the same priority (1-100)"`
		Status        string    `json:"status"`
	} `json:"body"`
}
type GetSMTPRequest struct {
	ID int `param:"id"`
}
type DeleteSMTPRequest struct {
	ID int `param:"id"`
}
type TestSMTPRequest struct {
	ID int `param:"id"`
}
type SMTPStatsRequest struct {
	ID   int `param:"id"`
	Days int `query:"days" default:"30" doc:"Number of UTC days to cover, today included (1-365)"`
}
type SMTPStatsSummaryRequest struct {
	Days int    `query:"days" default:"30" doc:"Number of UTC days to cover, today included (1-365); ignored when from or to is set"`
	From string `query:"from" doc:"First UTC day, like 2026-01-31"`
	To   string `query:"to" doc:"Last UTC day, like 2026-01-31"`
}

type ResolveSMTPRequest struct {
	Sender string `query:"sender" required:"true" doc:"Sender address to check"`
}

// SMTPResolution lists the servers an email from Sender would try, in order, and why the others are left out.
type SMTPResolution struct {
	Sender     string          `json:"sender"`
	Candidates []SMTPCandidate `json:"candidates"`
	Skipped    []SMTPSkipped   `json:"skipped"`
	Problem    string          `json:"problem,omitempty" doc:"no_enabled_server or sender_not_allowed when no server of the workspace would send"`
}

type SMTPCandidate struct {
	ID          uint       `json:"id"`
	Name        string     `json:"name"`
	Host        string     `json:"host"`
	Priority    int        `json:"priority"`
	Weight      int        `json:"weight"`
	Match       string     `json:"match" doc:"listed when allowed_emails names the sender, any_sender when the list is empty"`
	PausedUntil *time.Time `json:"paused_until,omitempty"`
}

type SMTPSkipped struct {
	ID     uint   `json:"id"`
	Name   string `json:"name"`
	Host   string `json:"host"`
	Reason string `json:"reason" doc:"disabled, invalid or sender_not_allowed"`
}

const maxSMTPNameLength = 100

const maxSMTPStatsDays = 365

// statsWindow turns a day count into the UTC range ending today; out-of-range values fall back to 30.
func statsWindow(days int) (time.Time, time.Time) {
	if days < 1 || days > maxSMTPStatsDays {
		days = 30
	}
	to := time.Now().UTC()
	return to.AddDate(0, 0, -(days - 1)), to
}

func NewSMTPHandler(repo *repositories.SMTPRepository, domainRepo *repositories.DomainRepository, audit *audit.Logger) *SMTPHandler {
	return &SMTPHandler{repo: repo, domainRepo: domainRepo, sender: email.NewSMTPSender(), audit: audit}
}

// validateAllowedEmails requires each address's domain to be one of the scope's; no domains allows all.
func (h *SMTPHandler) validateAllowedEmails(scope repositories.ResourceScope, emails []string) error {
	if len(emails) == 0 {
		return nil
	}

	domains, _, err := h.domainRepo.FindByScope(scope, 1000, 0)
	if err != nil {
		return fmt.Errorf("failed to load domains")
	}

	if len(domains) == 0 {
		return nil
	}

	domainSet := make(map[string]bool, len(domains))
	for _, d := range domains {
		domainSet[strings.ToLower(d.Domain)] = true
	}

	for _, addr := range emails {
		parts := strings.SplitN(addr, "@", 2)
		if len(parts) != 2 {
			return fmt.Errorf("invalid email address: %s", addr)
		}
		domain := strings.ToLower(parts[1])
		if !domainSet[domain] {
			return fmt.Errorf("domain %q is not in your verified domains", domain)
		}
	}
	return nil
}

func (h *SMTPHandler) SetQuota(q QuotaChecker, db *gorm.DB) {
	h.quota = q
	h.db = db
}

func (h *SMTPHandler) Create(c *okapi.Context, req *CreateSMTPRequest) error {
	if err := requireEdit(c); err != nil {
		return c.AbortForbidden("Insufficient workspace permissions", err)
	}
	scope := getScope(c)

	if h.quota != nil {
		if err := h.quota.CheckQuota(h.db, scope.UserID, scope.WorkspaceID, "smtp_servers"); err != nil {
			return c.AbortForbidden("SMTP server quota exceeded for this workspace", err)
		}
	}

	name := strings.TrimSpace(req.Body.Name)
	if len(name) > maxSMTPNameLength {
		return c.AbortBadRequest(fmt.Sprintf("name must be at most %d characters", maxSMTPNameLength))
	}
	if err := h.validateAllowedEmails(scope, req.Body.AllowedEmails); err != nil {
		return c.AbortBadRequest(err.Error())
	}
	weight := req.Body.Weight
	if weight == 0 {
		weight = 1
	}
	if err := validateRouting(req.Body.Priority, weight); err != nil {
		return c.AbortBadRequest(err.Error())
	}

	encryption := req.Body.Encryption
	if encryption == "" {
		encryption = models.EncryptionNone
	}

	server := &models.SMTPServer{
		UserID:        scope.UserID,
		WorkspaceID:   scope.WorkspaceID,
		Name:          name,
		Host:          req.Body.Host,
		Port:          req.Body.Port,
		Username:      req.Body.Username,
		Password:      req.Body.Password,
		Encryption:    encryption,
		MaxRetries:    req.Body.MaxRetries,
		AllowedEmails: req.Body.AllowedEmails,
		Priority:      req.Body.Priority,
		Weight:        weight,
	}

	now := time.Now()
	server.ValidatedAt = &now
	if err := h.sender.TestConnection(server); err != nil {
		server.Status = models.SMTPStatusInvalid
		server.ValidationError = email.DescribeSMTPError(err)
	} else {
		server.Status = models.SMTPStatusEnabled
		server.ValidationError = ""
	}

	if err := h.repo.Create(server); err != nil {
		return c.AbortInternalServerError("failed to create SMTP server", err)
	}

	h.audit.LogCtx(c, "smtp.created", "SMTP server created: "+req.Body.Host, nil)

	return created(c, server)
}

func (h *SMTPHandler) Get(c *okapi.Context, req *GetSMTPRequest) error {
	server, err := h.repo.FindByID(uint(req.ID))
	if err != nil || !ownsResource(c, server.UserID, server.WorkspaceID) {
		return c.AbortNotFound("SMTP server not found")
	}

	return ok(c, server)
}

func (h *SMTPHandler) Stats(c *okapi.Context, req *SMTPStatsRequest) error {
	server, err := h.repo.FindByID(uint(req.ID))
	if err != nil || !ownsResource(c, server.UserID, server.WorkspaceID) {
		return c.AbortNotFound("SMTP server not found")
	}
	from, to := statsWindow(req.Days)
	stats, err := h.repo.Stats(server.ID, from, to)
	if err != nil {
		return c.AbortInternalServerError("failed to load SMTP server statistics")
	}
	return ok(c, stats)
}

func (h *SMTPHandler) StatsSummary(c *okapi.Context, req *SMTPStatsSummaryRequest) error {
	from, to := statsWindow(req.Days)
	if req.From != "" || req.To != "" {
		var err error
		if from, to, err = parseTimeRange(req.From, req.To); err != nil {
			return c.AbortBadRequest(err.Error())
		}
	}
	stats, err := h.repo.StatsByScope(getScope(c), from, to)
	if err != nil {
		return c.AbortInternalServerError("failed to load SMTP server statistics")
	}
	return ok(c, stats)
}

// Resolve shows which servers would send as an address, using the same ranking as a real send minus the weighted draw.
func (h *SMTPHandler) Resolve(c *okapi.Context, req *ResolveSMTPRequest) error {
	sender := strings.TrimSpace(req.Sender)
	if sender == "" {
		return c.AbortBadRequest("sender is required")
	}
	servers, _, err := h.repo.FindByScope(getScope(c), 1000, 0)
	if err != nil {
		return c.AbortInternalServerError("failed to load SMTP servers")
	}
	res := ResolveSMTPServers(servers, sender, time.Now())
	return ok(c, res)
}

// ResolveSMTPServers explains the selection order for sender over all of a scope's servers.
func ResolveSMTPServers(servers []models.SMTPServer, sender string, now time.Time) SMTPResolution {
	res := SMTPResolution{Sender: sender, Candidates: []SMTPCandidate{}, Skipped: []SMTPSkipped{}}
	var enabled []models.SMTPServer
	for _, s := range servers {
		if s.IsEnabled() {
			enabled = append(enabled, s)
			continue
		}
		res.Skipped = append(res.Skipped, SMTPSkipped{ID: s.ID, Name: s.Name, Host: s.Host, Reason: s.Status})
	}
	ranked, err := repositories.RankSMTPServersForSender(enabled, sender)
	switch {
	case errors.Is(err, repositories.ErrNoSMTPServer):
		res.Problem = "no_enabled_server"
	case errors.Is(err, repositories.ErrSenderNotAllowed):
		res.Problem = "sender_not_allowed"
	}
	used := make(map[uint]bool, len(ranked))
	for _, s := range ranked {
		used[s.ID] = true
		cand := SMTPCandidate{ID: s.ID, Name: s.Name, Host: s.Host, Priority: s.Priority, Weight: s.Weight, Match: "any_sender"}
		if len(s.AllowedEmails) > 0 {
			cand.Match = "listed"
		}
		if s.CircuitOpen(now) {
			cand.PausedUntil = s.CircuitOpenUntil
		}
		res.Candidates = append(res.Candidates, cand)
	}
	for _, s := range enabled {
		if !used[s.ID] {
			res.Skipped = append(res.Skipped, SMTPSkipped{ID: s.ID, Name: s.Name, Host: s.Host, Reason: "sender_not_allowed"})
		}
	}
	return res
}

func (h *SMTPHandler) Update(c *okapi.Context, req *UpdateSMTPRequest) error {
	if err := requireEdit(c); err != nil {
		return c.AbortForbidden("Insufficient workspace permissions", err)
	}
	server, err := h.repo.FindByID(uint(req.ID))
	if err != nil || !ownsResource(c, server.UserID, server.WorkspaceID) {
		return c.AbortNotFound("SMTP server not found")
	}

	before := *server
	connectionChanged := false

	if req.Body.Name != nil {
		name := strings.TrimSpace(*req.Body.Name)
		if len(name) > maxSMTPNameLength {
			return c.AbortBadRequest(fmt.Sprintf("name must be at most %d characters", maxSMTPNameLength))
		}
		server.Name = name
	}
	if req.Body.Host != "" && req.Body.Host != server.Host {
		server.Host = req.Body.Host
		connectionChanged = true
	}
	if req.Body.Port != 0 && req.Body.Port != server.Port {
		server.Port = req.Body.Port
		connectionChanged = true
	}
	if req.Body.Username != "" && req.Body.Username != server.Username {
		server.Username = req.Body.Username
		connectionChanged = true
	}
	if req.Body.Password != "" {
		server.Password = req.Body.Password
		connectionChanged = true
	}
	if req.Body.Encryption != "" && req.Body.Encryption != server.Encryption {
		server.Encryption = req.Body.Encryption
		connectionChanged = true
	}
	if redirectsStoredPassword(&before, server, req.Body.Password) {
		return c.AbortBadRequest(errPasswordNeeded)
	}
	if req.Body.MaxRetries != nil {
		server.MaxRetries = *req.Body.MaxRetries
	}
	if req.Body.AllowedEmails != nil {
		if err := h.validateAllowedEmails(repositories.ResourceScope{UserID: server.UserID, WorkspaceID: server.WorkspaceID}, *req.Body.AllowedEmails); err != nil {
			return c.AbortBadRequest(err.Error())
		}
		server.AllowedEmails = *req.Body.AllowedEmails
	}
	if req.Body.Priority != nil {
		server.Priority = *req.Body.Priority
	}
	if req.Body.Weight != nil {
		server.Weight = *req.Body.Weight
	}
	if err := validateRouting(server.Priority, server.Weight); err != nil {
		return c.AbortBadRequest(err.Error())
	}

	if req.Body.Status != "" {
		switch req.Body.Status {
		case models.SMTPStatusDisabled:
			server.Status = models.SMTPStatusDisabled
			server.ValidationError = ""
		case models.SMTPStatusEnabled:
			now := time.Now()
			server.ValidatedAt = &now
			if err := h.sender.TestConnection(server); err != nil {
				server.Status = models.SMTPStatusInvalid
				server.ValidationError = email.DescribeSMTPError(err)
			} else {
				server.Status = models.SMTPStatusEnabled
				server.ValidationError = ""
				closeCircuit(server)
			}
		}
	} else if connectionChanged {
		now := time.Now()
		server.ValidatedAt = &now
		testErr := h.sender.TestConnection(server)
		server.Status = statusAfterTest(server.Status, testErr)
		server.ValidationError = ""
		if testErr != nil {
			server.ValidationError = email.DescribeSMTPError(testErr)
		} else {
			closeCircuit(server)
		}
	}

	if err := h.repo.Update(server); err != nil {
		return c.AbortInternalServerError("failed to update SMTP server")
	}

	h.audit.LogCtx(c, "smtp.updated", "SMTP server updated: "+server.Host, nil)

	return ok(c, server)
}

func (h *SMTPHandler) List(c *okapi.Context, req *ListRequest) error {
	page, size, offset := normalizePageParams(req.Page, req.Size)

	servers, total, err := h.repo.FindByScope(getScope(c), size, offset)
	if err != nil {
		return c.AbortInternalServerError("failed to list SMTP servers")
	}

	return paginated(c, servers, total, page, size)
}

func (h *SMTPHandler) Delete(c *okapi.Context, req *DeleteSMTPRequest) error {
	if err := requireEdit(c); err != nil {
		return c.AbortForbidden("Insufficient workspace permissions", err)
	}
	server, err := h.repo.FindByID(uint(req.ID))
	if err != nil || !ownsResource(c, server.UserID, server.WorkspaceID) {
		return c.AbortNotFound("SMTP server not found")
	}
	// Provisioned from configuration for the platform's own mail; a restart would recreate it anyway.
	if server.IsSystem {
		return c.AbortConflict("the system SMTP server is provisioned from POSTA_SYSTEM_SMTP_* and cannot be deleted")
	}

	if err := h.repo.Delete(server.ID); err != nil {
		return c.AbortInternalServerError("failed to delete SMTP server")
	}

	h.audit.LogCtx(c, "smtp.deleted", "SMTP server deleted: "+server.Host, nil)

	return noContent(c)
}

func (h *SMTPHandler) Test(c *okapi.Context, req *TestSMTPRequest) error {
	if err := requireEdit(c); err != nil {
		return c.AbortForbidden("Insufficient workspace permissions", err)
	}
	server, err := h.repo.FindByID(uint(req.ID))
	if err != nil || !ownsResource(c, server.UserID, server.WorkspaceID) {
		return c.AbortNotFound("SMTP server not found")
	}

	now := time.Now()
	testErr := h.sender.TestConnection(server)
	status := statusAfterTest(server.Status, testErr)
	if testErr != nil {
		// Workspace members read this: the reason, not the network details.
		reason := email.DescribeSMTPError(testErr)
		_ = h.repo.SetStatus(server.ID, status, reason)
		return ok(c, okapi.M{
			"success":      false,
			"message":      reason,
			"status":       status,
			"validated_at": now,
		})
	}

	_ = h.repo.SetStatus(server.ID, status, "")
	_ = h.repo.RecordSuccess(server.ID)
	return ok(c, okapi.M{
		"success":      true,
		"message":      "connection successful",
		"status":       status,
		"validated_at": now,
	})
}

// statusAfterTest keeps a manually disabled server disabled: only an explicit status change re-enables it.
func statusAfterTest(current string, testErr error) string {
	switch {
	case current == models.SMTPStatusDisabled:
		return models.SMTPStatusDisabled
	case testErr != nil:
		return models.SMTPStatusInvalid
	default:
		return models.SMTPStatusEnabled
	}
}

const errPasswordNeeded = "enter the SMTP password again to change the host, port or encryption"

// redirectsStoredPassword catches an update that would send the saved, write-only password to a server it was not entered for.
func redirectsStoredPassword(before, after *models.SMTPServer, newPassword string) bool {
	if newPassword != "" || before.Password == "" {
		return false
	}
	return before.Host != after.Host || before.Port != after.Port || before.Encryption != after.Encryption
}

func closeCircuit(server *models.SMTPServer) {
	server.ConsecutiveFailures = 0
	server.CircuitOpenUntil = nil
}

func validateRouting(priority, weight int) error {
	if priority < 0 || priority > models.SMTPMaxPriority {
		return fmt.Errorf("priority must be between 0 and %d", models.SMTPMaxPriority)
	}
	if weight < 1 || weight > models.SMTPMaxWeight {
		return fmt.Errorf("weight must be between 1 and %d", models.SMTPMaxWeight)
	}
	return nil
}
