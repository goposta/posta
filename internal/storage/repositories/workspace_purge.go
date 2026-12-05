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

package repositories

import (
	"encoding/json"

	"github.com/goposta/posta/internal/models"
	"gorm.io/gorm"
)

// workspaceChildDeletes clear rows that reach a workspace only through a parent row, before the parents go.
var workspaceChildDeletes = []string{
	"DELETE FROM tracking_events WHERE campaign_message_id IN (SELECT cm.id FROM campaign_messages cm JOIN campaigns c ON c.id = cm.campaign_id WHERE c.workspace_id = @ws)" +
		" OR tracked_link_id IN (SELECT tl.id FROM tracked_links tl JOIN campaigns c ON c.id = tl.campaign_id WHERE c.workspace_id = @ws)",
	"DELETE FROM tracked_links WHERE campaign_id IN (SELECT id FROM campaigns WHERE workspace_id = @ws)",
	"DELETE FROM campaign_messages WHERE campaign_id IN (SELECT id FROM campaigns WHERE workspace_id = @ws)" +
		" OR subscriber_id IN (SELECT id FROM subscribers WHERE workspace_id = @ws)",
	"DELETE FROM subscriber_list_members WHERE list_id IN (SELECT id FROM subscriber_lists WHERE workspace_id = @ws)" +
		" OR subscriber_id IN (SELECT id FROM subscribers WHERE workspace_id = @ws)",
	"DELETE FROM subscriber_list_unsubscribes WHERE list_id IN (SELECT id FROM subscriber_lists WHERE workspace_id = @ws)" +
		" OR subscriber_id IN (SELECT id FROM subscribers WHERE workspace_id = @ws)",
	"DELETE FROM contact_list_members WHERE list_id IN (SELECT id FROM contact_lists WHERE workspace_id = @ws)",
	"UPDATE templates SET active_version_id = NULL WHERE workspace_id = @ws",
	"DELETE FROM template_localizations WHERE version_id IN (SELECT v.id FROM template_versions v JOIN templates t ON t.id = v.template_id WHERE t.workspace_id = @ws)",
	"DELETE FROM template_versions WHERE template_id IN (SELECT id FROM templates WHERE workspace_id = @ws)",
	"DELETE FROM team_members WHERE team_id IN (SELECT id FROM teams WHERE workspace_id = @ws)",
	"DELETE FROM smtp_server_daily_stats WHERE smtp_server_id IN (SELECT id FROM smtp_servers WHERE workspace_id = @ws)",
	"DELETE FROM webhook_deliveries WHERE webhook_id IN (SELECT id FROM webhooks WHERE workspace_id = @ws)",
	"DELETE FROM o_auth_accounts WHERE provider_id IN (SELECT id FROM o_auth_providers WHERE workspace_id = @ws)",
	"UPDATE users SET default_workspace_id = NULL WHERE default_workspace_id = @ws",
}

// workspaceTables holds every table with a workspace_id column, children before parents; a DB test keeps it complete.
var workspaceTables = []string{
	"webhook_deliveries",
	"webhooks",
	"bounces",
	"suppressions",
	"emails",
	"events",
	"notifications",
	"chat_messages",
	"chat_widget_clicks",
	"chat_widget_assets",
	"chat_conversations",
	"chat_visitors",
	"chat_snippets",
	"chat_widgets",
	"message_replies",
	"messages",
	"message_filters",
	"form_rules",
	"forms",
	"teams",
	"campaigns",
	"subscriber_lists",
	"subscribers",
	"contact_lists",
	"contacts",
	"unsubscribe_lists",
	"templates",
	"style_sheets",
	"languages",
	"inbound_emails",
	"domains",
	"smtp_credentials",
	"smtp_servers",
	"api_keys",
	"ldap_group_mappings",
	"workspace_sso_configs",
	"o_auth_providers",
	"workspace_settings",
	"workspace_invitations",
	"workspace_members",
}

// PurgeWorkspace hard-deletes a workspace and everything in it within tx, returning the blob keys to delete after commit.
func PurgeWorkspace(tx *gorm.DB, workspaceID uint) ([]string, error) {
	keys, err := workspaceBlobKeys(tx, workspaceID)
	if err != nil {
		return nil, err
	}
	args := map[string]any{"ws": workspaceID}
	for _, stmt := range workspaceChildDeletes {
		if err := tx.Exec(stmt, args).Error; err != nil {
			return nil, err
		}
	}
	for _, table := range workspaceTables {
		if err := tx.Exec("DELETE FROM "+table+" WHERE workspace_id = ?", workspaceID).Error; err != nil {
			return nil, err
		}
	}
	if err := tx.Exec("DELETE FROM workspaces WHERE id = ?", workspaceID).Error; err != nil {
		return nil, err
	}
	return keys, nil
}

func workspaceBlobKeys(tx *gorm.DB, workspaceID uint) ([]string, error) {
	var keys []string

	var outbound []string
	if err := tx.Model(&models.Email{}).Where("workspace_id = ? AND attachments_json <> ''", workspaceID).
		Pluck("attachments_json", &outbound).Error; err != nil {
		return nil, err
	}
	for _, js := range outbound {
		var atts []models.Attachment
		if json.Unmarshal([]byte(js), &atts) != nil {
			continue
		}
		for _, a := range atts {
			if a.StorageKey != "" {
				keys = append(keys, a.StorageKey)
			}
		}
	}

	var inbound []models.InboundEmail
	if err := tx.Unscoped().Select("attachments_json", "raw_storage_key").
		Where("workspace_id = ? AND (attachments_json <> '' OR raw_storage_key <> '')", workspaceID).
		Find(&inbound).Error; err != nil {
		return nil, err
	}
	for _, rec := range inbound {
		keys = append(keys, AttachmentBlobKeys(rec.AttachmentsJSON)...)
		if rec.RawStorageKey != "" {
			keys = append(keys, rec.RawStorageKey)
		}
	}

	var messageAtts []string
	if err := tx.Unscoped().Model(&models.Message{}).Where("workspace_id = ? AND attachments_json <> ''", workspaceID).
		Pluck("attachments_json", &messageAtts).Error; err != nil {
		return nil, err
	}
	for _, js := range messageAtts {
		keys = append(keys, AttachmentBlobKeys(js)...)
	}

	chatKeys, err := attachmentKeys(tx.Unscoped(), "workspace_id = ?", workspaceID)
	if err != nil {
		return nil, err
	}
	keys = append(keys, chatKeys...)

	var assetKeys []string
	if err := tx.Model(&models.ChatWidgetAsset{}).Where("workspace_id = ? AND key <> ''", workspaceID).
		Pluck("key", &assetKeys).Error; err != nil {
		return nil, err
	}
	return append(keys, assetKeys...), nil
}
