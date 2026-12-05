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

package worker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"

	"github.com/goposta/posta/internal/metrics"
	"github.com/goposta/posta/internal/models"
	"github.com/goposta/posta/internal/services/email"
	"github.com/goposta/posta/internal/services/webhook"
	"github.com/goposta/posta/internal/storage/blob"
	"github.com/goposta/posta/internal/storage/repositories"
	"github.com/hibiken/asynq"
	"github.com/jkaninda/logger"
)

type EmailSendHandler struct {
	emailRepo       *repositories.EmailRepository
	smtpRepo        *repositories.SMTPRepository
	serverRepo      *repositories.ServerRepository
	domainRepo      *repositories.DomainRepository
	contactRepo     *repositories.ContactRepository
	messageRepo     *repositories.CampaignMessageRepository
	campaignRepo    *repositories.CampaignRepository
	suppressionRepo *repositories.SuppressionRepository
	bounceRepo      *repositories.BounceRepository
	autoSuppress    bool
	sender          *email.SMTPSender
	stamper         *email.Stamper
	dispatcher      *webhook.Dispatcher
	blobStore       blob.Store
	onSent          func()
	onFailed        func()
}

func NewEmailSendHandler(
	emailRepo *repositories.EmailRepository,
	smtpRepo *repositories.SMTPRepository,
	serverRepo *repositories.ServerRepository,
	domainRepo *repositories.DomainRepository,
	contactRepo *repositories.ContactRepository,
	dispatcher *webhook.Dispatcher,
) *EmailSendHandler {
	return &EmailSendHandler{
		emailRepo:   emailRepo,
		smtpRepo:    smtpRepo,
		serverRepo:  serverRepo,
		domainRepo:  domainRepo,
		contactRepo: contactRepo,
		sender:      email.NewSMTPSender(),
		dispatcher:  dispatcher,
	}
}

func (h *EmailSendHandler) SetBlobStore(bs blob.Store) { h.blobStore = bs }

func (h *EmailSendHandler) SetCampaignMessageRepo(r *repositories.CampaignMessageRepository) {
	h.messageRepo = r
}

// SetCampaignRepo makes already-queued emails for cancelled or paused campaigns drop instead of send.
func (h *EmailSendHandler) SetCampaignRepo(r *repositories.CampaignRepository) {
	h.campaignRepo = r
}

// SetStamper enables X-Mailer/X-Posta-* stamping and optional X-Posta-Signature HMAC; nil disables it.
func (h *EmailSendHandler) SetStamper(s *email.Stamper) {
	h.stamper = s
}

// SetSuppressionRepo enables auto-suppression of recipients permanently rejected by the receiving server.
func (h *EmailSendHandler) SetSuppressionRepo(r *repositories.SuppressionRepository) {
	h.suppressionRepo = r
}

// SetBounceRepo lets the handler record a hard bounce when a recipient is permanently rejected.
func (h *EmailSendHandler) SetBounceRepo(r *repositories.BounceRepository) {
	h.bounceRepo = r
}

// SetAutoSuppress(false) sends permanent (5xx) recipient rejections down the normal retry path.
func (h *EmailSendHandler) SetAutoSuppress(enabled bool) {
	h.autoSuppress = enabled
}

func (h *EmailSendHandler) OnSent(fn func()) { h.onSent = fn }

// OnFailed sets a callback invoked after each permanently failed email send.
func (h *EmailSendHandler) OnFailed(fn func()) { h.onFailed = fn }

func (h *EmailSendHandler) ProcessTask(ctx context.Context, t *asynq.Task) error {
	var payload EmailSendPayload
	if err := json.Unmarshal(t.Payload(), &payload); err != nil {
		return fmt.Errorf("failed to unmarshal payload: %w", err)
	}

	em, err := h.emailRepo.FindByID(payload.EmailID)
	if err != nil {
		return fmt.Errorf("email not found: %w", err)
	}

	var campaign *models.Campaign
	// A paused campaign releases the message to pending so Resume re-dispatches it; cancelled drops it for good.
	if h.messageRepo != nil && h.campaignRepo != nil {
		if msg, mErr := h.messageRepo.FindByEmailID(em.ID); mErr == nil {
			if camp, cErr := h.campaignRepo.FindByID(msg.CampaignID); cErr == nil {
				campaign = camp
				switch camp.Status {
				case models.CampaignStatusCancelled:
					_ = h.messageRepo.UpdateStatus(msg.ID, models.CampaignMsgSkipped, "campaign cancelled")
					em.Status = models.EmailStatusFailed
					em.ErrorMessage = "campaign cancelled"
					_ = h.emailRepo.Update(em)
					logger.Info("worker: dropping email for cancelled campaign", "email_id", em.ID, "campaign_id", camp.ID)
					return nil
				case models.CampaignStatusPaused:
					_ = h.messageRepo.UpdateStatus(msg.ID, models.CampaignMsgPending, "")
					em.Status = models.EmailStatusQueued
					_ = h.emailRepo.Update(em)
					logger.Info("worker: releasing email back to pending (campaign paused)", "email_id", em.ID, "campaign_id", camp.ID)
					return nil
				}
			}
		}
	}

	em.Status = models.EmailStatusProcessing
	_ = h.emailRepo.Update(em)

	senderAddr := em.Sender
	if parsed, err := mail.ParseAddress(em.Sender); err == nil {
		senderAddr = parsed.Address
	}

	// Prefer the workspace or user's own SMTP server, then a shared one whose allowed_domains covers the sender.
	var smtpServer *models.SMTPServer
	var sharedServerID uint // non-zero when a shared server is used

	candidates, err := h.smtpRepo.FindCandidatesForSender(em.UserID, em.WorkspaceID, senderAddr)
	switch {
	case err == nil:
		smtpServer = &candidates[0]
	case errors.Is(err, repositories.ErrSenderNotAllowed):
		h.markFailed(em, fmt.Sprintf("no SMTP server allows sender %q", em.Sender))
		return nil
	case !errors.Is(err, repositories.ErrNoSMTPServer):
		return fmt.Errorf("find SMTP server: %w", err)
	default:
		if h.serverRepo != nil {
			domain := senderDomain(senderAddr)
			if domain != "" {
				shared, serr := h.serverRepo.FindEnabledByDomain(domain)
				if serr == nil {
					// In strict mode the sender's domain must be ownership-verified.
					if shared.SecurityMode == models.ServerSecurityModeStrict {
						if h.domainRepo == nil || !h.domainRepo.IsOwnershipVerified(em.UserID, domain) {
							h.markFailed(em, fmt.Sprintf("shared server %q requires verified domain ownership for %q", shared.Name, domain))
							return nil
						}
					}
					smtpServer = shared.ToSMTPServer()
					sharedServerID = shared.ID
				}
			}
		}
	}

	if smtpServer == nil {
		h.markFailed(em, "no SMTP server configured for this account or domain")
		// Don't retry – adding a server won't happen automatically.
		return nil
	}

	em.SMTPHostname = smtpServer.Host
	if sharedServerID == 0 {
		em.SMTPServerID = &smtpServer.ID
	}
	_ = h.emailRepo.Update(em)

	if em.TextBody == "" && em.HTMLBody != "" {
		em.TextBody = email.HTMLToText(em.HTMLBody)
	}

	attachments, err := email.LoadAttachments(ctx, em, h.blobStore)
	if err != nil {
		h.markFailed(em, fmt.Sprintf("failed to load attachments: %v", err))
		return nil
	}
	// An attachment with no payload would go out as a zero-byte file; fail loudly instead.
	for _, att := range attachments {
		if att.Content == "" {
			h.markFailed(em, fmt.Sprintf("attachment %q has no content", att.Filename))
			return nil
		}
	}

	var headers map[string]string
	if em.HeadersJSON != "" {
		_ = json.Unmarshal([]byte(em.HeadersJSON), &headers)
	}
	if headers == nil {
		headers = make(map[string]string)
	}

	// Drop recipients that became suppressed since this email was enqueued
	recipients := []string(em.Recipients)
	if h.suppressionRepo != nil {
		scope := repositories.ResourceScope{UserID: em.UserID, WorkspaceID: em.WorkspaceID}
		if filtered, fErr := h.suppressionRepo.FilterSuppressedForList(scope, recipients, em.UnsubscribeListID); fErr == nil {
			if len(filtered) == 0 {
				em.Status = models.EmailStatusSuppressed
				em.ErrorMessage = "all recipients are suppressed"
				_ = h.emailRepo.Update(em)
				if h.messageRepo != nil {
					if msg, mErr := h.messageRepo.FindByEmailID(em.ID); mErr == nil {
						_ = h.messageRepo.UpdateStatus(msg.ID, models.CampaignMsgSkipped, "recipient suppressed")
					}
				}
				logger.Info("worker: skipping email, all recipients suppressed", "id", em.ID)
				return nil
			}
			recipients = filtered
		}
	}

	// Campaign mail gets campaign-aware headers, the rest transactional ones; a final HMAC signs the identity.
	if h.stamper != nil {
		var campMsg *models.CampaignMessage
		if h.messageRepo != nil {
			if m, err := h.messageRepo.FindByEmailID(em.ID); err == nil {
				campMsg = m
			}
		}
		if campMsg != nil {
			// The campaign processor only rewrites HTML bodies, and only when tracking is configured.
			tracked := em.HTMLBody != "" && em.ListUnsubscribeURL != ""
			trackOpens, trackClicks := tracked, tracked
			if campaign != nil {
				trackOpens = tracked && campaign.TrackOpens
				trackClicks = tracked && campaign.TrackClicks
			}
			h.stamper.StampCampaign(
				headers, em,
				campMsg.CampaignID, campMsg.ID,
				trackOpens, trackClicks,
			)
		} else {
			h.stamper.StampTransactional(headers, em)
		}
		h.stamper.Sign(headers, em, recipients, em.Subject)
	}

	send := func(srv *models.SMTPServer) error {
		return h.sender.Send(srv, em.Sender, recipients, em.Subject, em.HTMLBody, em.TextBody, attachments, headers, em.ListUnsubscribeURL, em.ListUnsubscribeMailto, em.ListUnsubscribePost)
	}
	var sendErr error
	if len(candidates) > 0 {
		var used *models.SMTPServer
		used, sendErr = email.SendWithFailover(h.smtpRepo, candidates, send)
		if used != nil && used.ID != smtpServer.ID {
			smtpServer = used
			em.SMTPHostname = used.Host
			em.SMTPServerID = &used.ID
		}
	} else {
		sendErr = send(smtpServer)
	}

	if err := sendErr; err != nil {
		// Increment the shared server's failure counter regardless of outcome.
		if sharedServerID != 0 && h.serverRepo != nil {
			go h.serverRepo.IncrementFailedCount(sharedServerID)
		}

		// A 5xx at RCPT TO (e.g. 550 user unknown) is a hard bounce: suppress and stop, since retrying it is pointless.
		if se, ok := permanentRejection(err); ok && h.autoSuppress {
			h.handlePermanentRejection(em, se)
			logger.Info("worker: recipient permanently rejected, suppressed", "id", em.ID, "recipient", se.Recipient, "code", se.Code)
			return nil
		}

		retried, _ := asynq.GetRetryCount(ctx)
		// Nothing was attempted while every circuit is open, so the email keeps its retry budget.
		if countsAttempt(payload.Resend, retried) && !errors.Is(err, email.ErrSMTPUnavailable) {
			em.RetryCount++
		}
		em.ErrorMessage = err.Error()

		// The SMTP server's max_retries caps attempts across every task for this email, not just this one.
		if serverRetryLimitReached(smtpServer, em.RetryCount) {
			em.Status = models.EmailStatusFailed
			_ = h.emailRepo.Update(em)
			logger.Debug("worker: email send failed, SMTP server retry limit reached", "id", em.ID, "attempt", em.RetryCount, "max_retries", smtpServer.MaxRetries, "error", err)
			return fmt.Errorf("SMTP send failed: %w: %w", err, asynq.SkipRetry)
		}

		// Stay queued while Asynq still holds a retry, so the retry worker does not enqueue a second task for it.
		if !taskRetriesExhausted(ctx) {
			em.Status = models.EmailStatusQueued
			_ = h.emailRepo.Update(em)
			logger.Debug("worker: email send failed, will retry", "id", em.ID, "attempt", em.RetryCount, "error", err)
			return fmt.Errorf("SMTP send failed: %w", err)
		}

		em.Status = models.EmailStatusFailed
		_ = h.emailRepo.Update(em)
		if retryWorkerResends(smtpServer, sharedServerID) {
			logger.Debug("worker: email send failed, left for the retry worker", "id", em.ID, "attempt", em.RetryCount, "max_retries", smtpServer.MaxRetries, "error", err)
			return fmt.Errorf("SMTP send failed: %w: %w", err, errResentLater)
		}
		logger.Debug("worker: email send failed, no retries left", "id", em.ID, "attempt", em.RetryCount, "error", err)
		return fmt.Errorf("SMTP send failed: %w", err)
	}

	now := time.Now()
	em.Status = models.EmailStatusSent
	em.SentAt = &now
	em.ErrorMessage = ""
	_ = h.emailRepo.Update(em)
	if sharedServerID != 0 && h.serverRepo != nil {
		go h.serverRepo.IncrementSentCount(sharedServerID)
	}
	h.dispatcher.Dispatch(em.UserID, em.WorkspaceID, "email.sent", em.UUID, em.Sender)
	if h.onSent != nil {
		h.onSent()
	}
	if h.contactRepo != nil {
		go h.contactRepo.RecordSent(em.UserID, em.WorkspaceID, recipients)
	}
	if h.messageRepo != nil {
		if msg, err := h.messageRepo.FindByEmailID(em.ID); err == nil {
			_ = h.messageRepo.UpdateStatus(msg.ID, models.CampaignMsgSent, "")
		}
	}
	logger.Info("worker: email sent successfully", "id", em.ID)

	return nil
}

func (h *EmailSendHandler) markFailed(em *models.Email, reason string) {
	em.Status = models.EmailStatusFailed
	em.ErrorMessage = reason
	_ = h.emailRepo.Update(em)
	h.dispatcher.Dispatch(em.UserID, em.WorkspaceID, "email.failed", em.UUID, em.Sender)
	if h.onFailed != nil {
		h.onFailed()
	}
	if h.contactRepo != nil {
		go h.contactRepo.RecordFailed(em.UserID, em.WorkspaceID, em.Recipients)
	}
	if h.messageRepo != nil {
		if msg, err := h.messageRepo.FindByEmailID(em.ID); err == nil {
			_ = h.messageRepo.UpdateStatus(msg.ID, models.CampaignMsgFailed, reason)
		}
	}
}

// errResentLater marks a final task failure the retry worker picks up again, so the email has not failed for good.
var errResentLater = errors.New("the retry worker sends it again")

// serverRetryLimitReached reports whether an email has used up the attempts its SMTP server allows; 0 means no limit.
func serverRetryLimitReached(server *models.SMTPServer, attempts int) bool {
	return server != nil && server.MaxRetries > 0 && attempts >= server.MaxRetries
}

// countsAttempt is false only for the first try of a resend, which the retry worker counted when it enqueued it.
func countsAttempt(resend bool, retried int) bool {
	return !resend || retried > 0
}

// retryWorkerResends mirrors the retry worker's selection: enabled account servers with max_retries, never shared ones.
func retryWorkerResends(server *models.SMTPServer, sharedServerID uint) bool {
	return sharedServerID == 0 && server != nil && server.MaxRetries > 0 && server.IsEnabled()
}

// permanentFailure reports whether a failed attempt ends the email for good, which is when email.failed may fire.
func permanentFailure(err error, retriesExhausted bool) bool {
	if errors.Is(err, errResentLater) {
		return false
	}
	return retriesExhausted || errors.Is(err, asynq.SkipRetry)
}

// taskRetriesExhausted is true outside an Asynq context, so a failure there is final.
func taskRetriesExhausted(ctx context.Context) bool {
	retried, ok := asynq.GetRetryCount(ctx)
	if !ok {
		return true
	}
	maxRetry, ok := asynq.GetMaxRetry(ctx)
	if !ok {
		return true
	}
	return retried >= maxRetry
}

// Only a 5xx at RCPT TO counts; 4xx, connection and MAIL FROM/DATA failures return false and keep retrying.
func permanentRejection(err error) (*email.SendError, bool) {
	var se *email.SendError
	if errors.As(err, &se) && se.Permanent() && se.Stage == "RCPT TO" && se.Recipient != "" {
		return se, true
	}
	return nil, false
}

// handlePermanentRejection records a hard bounce, suppresses the recipient idempotently, and fails without retry.
func (h *EmailSendHandler) handlePermanentRejection(em *models.Email, se *email.SendError) {
	reason := se.Msg
	if reason == "" {
		reason = se.Error()
	}

	if h.bounceRepo != nil {
		bounce := &models.Bounce{
			UserID:      em.UserID,
			WorkspaceID: em.WorkspaceID,
			EmailID:     em.ID,
			Recipient:   se.Recipient,
			Type:        models.BounceTypeHard,
			Reason:      reason,
		}
		if err := h.bounceRepo.Create(bounce); err == nil {
			metrics.IncrementBounce(string(models.BounceTypeHard))
		}
	}

	// Add to the suppression list (idempotent — ignore "already suppressed").
	if h.suppressionRepo != nil {
		suppression := &models.Suppression{
			UserID:      em.UserID,
			WorkspaceID: em.WorkspaceID,
			Email:       se.Recipient,
			Reason:      fmt.Sprintf("auto-suppressed: SMTP %d %s", se.Code, reason),
		}
		if err := h.suppressionRepo.Upsert(suppression); err == nil {
			metrics.IncrementSuppression()
		}
	}

	em.Status = models.EmailStatusFailed
	em.ErrorMessage = se.Error()
	_ = h.emailRepo.Update(em)

	h.dispatcher.Dispatch(em.UserID, em.WorkspaceID, "email.failed", em.UUID, em.Sender)
	if h.onFailed != nil {
		h.onFailed()
	}
	if h.contactRepo != nil {
		go h.contactRepo.RecordFailed(em.UserID, em.WorkspaceID, em.Recipients)
	}
	if h.messageRepo != nil {
		if msg, err := h.messageRepo.FindByEmailID(em.ID); err == nil {
			_ = h.messageRepo.UpdateStatus(msg.ID, models.CampaignMsgFailed, reason)
		}
	}
}

func senderDomain(addr string) string {
	parts := strings.SplitN(addr, "@", 2)
	if len(parts) != 2 {
		return ""
	}
	return strings.ToLower(parts[1])
}

// ExhaustedErrorHandler marks emails permanently failed once Asynq exhausts all retries or skips them.
type ExhaustedErrorHandler struct {
	emailRepo  *repositories.EmailRepository
	dispatcher *webhook.Dispatcher
	onFailed   func()
}

func NewExhaustedErrorHandler(emailRepo *repositories.EmailRepository, dispatcher *webhook.Dispatcher, onFailed func()) *ExhaustedErrorHandler {
	return &ExhaustedErrorHandler{
		emailRepo:  emailRepo,
		dispatcher: dispatcher,
		onFailed:   onFailed,
	}
}

func (e *ExhaustedErrorHandler) HandleError(ctx context.Context, t *asynq.Task, err error) {
	if t.Type() != TypeEmailSend {
		return
	}
	// Asynq calls the error handler after every failed attempt; only a permanent failure is reported.
	if !permanentFailure(err, taskRetriesExhausted(ctx)) {
		return
	}
	var payload EmailSendPayload
	if jsonErr := json.Unmarshal(t.Payload(), &payload); jsonErr != nil {
		logger.Error("exhausted handler: failed to unmarshal payload", "error", jsonErr)
		return
	}
	em, findErr := e.emailRepo.FindByID(payload.EmailID)
	if findErr != nil {
		return
	}
	em.Status = models.EmailStatusFailed
	em.ErrorMessage = fmt.Sprintf("permanently failed after retries: %v", err)
	_ = e.emailRepo.Update(em)
	e.dispatcher.Dispatch(em.UserID, em.WorkspaceID, "email.failed", em.UUID, em.Sender)
	if e.onFailed != nil {
		e.onFailed()
	}
	logger.Error("worker: email permanently failed", "id", em.ID, "error", err)
}
