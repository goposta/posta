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
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/goposta/posta/internal/models"
	"github.com/goposta/posta/internal/storage/migration"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

var (
	purgeMigrateOnce sync.Once
	purgeMigrateErr  error
)

func purgeTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_DSN")
	if dsn == "" {
		t.Skip("TEST_DATABASE_DSN not set")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Skipf("no test database: %v", err)
	}
	purgeMigrateOnce.Do(func() { purgeMigrateErr = migration.Run(db) })
	if purgeMigrateErr != nil {
		t.Fatalf("migrate: %v", purgeMigrateErr)
	}
	tx := db.Begin()
	t.Cleanup(func() { tx.Rollback() })
	return tx
}

func TestWorkspacePurgeCoversSchema(t *testing.T) {
	tx := purgeTestDB(t)

	var withWorkspace []string
	if err := tx.Raw(`SELECT table_name FROM information_schema.columns
		WHERE table_schema = current_schema() AND column_name = 'workspace_id' ORDER BY 1`).
		Scan(&withWorkspace).Error; err != nil {
		t.Fatal(err)
	}
	for _, table := range withWorkspace {
		if !slices.Contains(workspaceTables, table) {
			t.Errorf("table %s has workspace_id but PurgeWorkspace does not delete it: add it to workspaceTables", table)
		}
	}
	for _, table := range workspaceTables {
		if !slices.Contains(withWorkspace, table) {
			t.Errorf("workspaceTables lists %s, which has no workspace_id column", table)
		}
	}

	var fks []struct{ Child, Parent string }
	if err := tx.Raw(`SELECT DISTINCT tc.table_name AS child, ccu.table_name AS parent
		FROM information_schema.table_constraints tc
		JOIN information_schema.constraint_column_usage ccu ON ccu.constraint_name = tc.constraint_name
		WHERE tc.constraint_type = 'FOREIGN KEY' AND tc.table_schema = current_schema()`).
		Scan(&fks).Error; err != nil {
		t.Fatal(err)
	}
	for _, fk := range fks {
		if slices.Contains(withWorkspace, fk.Child) || !slices.Contains(withWorkspace, fk.Parent) {
			continue
		}
		covered := slices.ContainsFunc(workspaceChildDeletes, func(stmt string) bool {
			return strings.HasPrefix(stmt, "DELETE FROM "+fk.Child+" ") || strings.HasPrefix(stmt, "UPDATE "+fk.Child+" ")
		})
		if !covered {
			t.Errorf("table %s references workspace table %s but PurgeWorkspace never clears it: add it to workspaceChildDeletes", fk.Child, fk.Parent)
		}
	}
}

type purgeFixture struct {
	t   *testing.T
	tx  *gorm.DB
	tag string
}

func (f purgeFixture) create(v any) {
	f.t.Helper()
	if err := f.tx.Create(v).Error; err != nil {
		f.t.Fatalf("create %T: %v", v, err)
	}
}

func (f purgeFixture) uniq(s string) string {
	return fmt.Sprintf("%s-%s-%d", f.tag, s, time.Now().UnixNano())
}

// seedPurgeWorkspace fills a workspace with rows on every dependency chain PurgeWorkspace has to order correctly.
func seedPurgeWorkspace(f purgeFixture, user uint) (uint, []string) {
	ws := &models.Workspace{DisplayName: f.tag, Name: f.uniq("ws"), OwnerID: user}
	f.create(ws)
	w := &ws.ID
	f.create(&models.WorkspaceMember{WorkspaceID: ws.ID, UserID: user, Role: models.WorkspaceRoleOwner})

	smtp := &models.SMTPServer{UserID: user, WorkspaceID: w, Host: "smtp.test", Port: 25}
	f.create(smtp)
	f.create(&models.SMTPServerDailyStat{SMTPServerID: smtp.ID, Day: time.Now().UTC().Truncate(24 * time.Hour), Sent: 1})

	key := &models.APIKey{UserID: user, WorkspaceID: w, Name: "k", KeyHash: f.uniq("hash"), KeyPrefix: "pk"}
	f.create(key)
	attKey := f.uniq("emails/att")
	em := &models.Email{UserID: user, WorkspaceID: w, APIKeyID: &key.ID, Sender: "a@test.local", Recipients: []string{"b@test.local"},
		Subject: "s", AttachmentsJSON: fmt.Sprintf(`[{"filename":"a.txt","storage_key":%q}]`, attKey)}
	f.create(em)
	f.create(&models.Bounce{UserID: user, WorkspaceID: w, EmailID: em.ID, Recipient: "b@test.local", Type: models.BounceTypeHard})

	tmpl := &models.Template{UserID: user, WorkspaceID: w, Name: f.uniq("tmpl")}
	f.create(tmpl)
	ver := &models.TemplateVersion{TemplateID: tmpl.ID, Version: 1}
	f.create(ver)
	f.tx.Model(tmpl).Update("active_version_id", ver.ID)

	list := &models.SubscriberList{UserID: user, WorkspaceID: w, Name: "l"}
	f.create(list)
	sub := &models.Subscriber{UserID: user, WorkspaceID: w, Email: f.uniq("sub") + "@test.local"}
	f.create(sub)
	f.create(&models.SubscriberListMember{ListID: list.ID, SubscriberID: sub.ID})
	camp := &models.Campaign{UserID: user, WorkspaceID: w, Name: "c", Subject: "s", FromEmail: "a@test.local", TemplateID: tmpl.ID, ListID: list.ID}
	f.create(camp)
	msg := &models.CampaignMessage{CampaignID: camp.ID, SubscriberID: sub.ID}
	f.create(msg)
	link := &models.TrackedLink{CampaignID: camp.ID, OriginalURL: "https://test.local", Hash: f.uniq("h")}
	f.create(link)
	f.create(&models.TrackingEvent{CampaignMessageID: msg.ID, TrackedLinkID: &link.ID, EventType: models.TrackingEventClick})

	cl := &models.ContactList{UserID: user, WorkspaceID: w, Name: "cl"}
	f.create(cl)
	f.create(&models.ContactListMember{ListID: cl.ID, Email: "m@test.local"})

	hook := &models.Webhook{UserID: user, WorkspaceID: w, URL: "https://test.local/hook", Events: []string{"email.sent"}}
	f.create(hook)
	f.create(&models.WebhookDelivery{WebhookID: hook.ID, UserID: user, Event: "email.sent", Status: models.WebhookDeliveryStatus("success")})

	dom := &models.Domain{UserID: user, WorkspaceID: w, Domain: f.uniq("d") + ".test", VerificationToken: "t"}
	f.create(dom)
	rawKey := f.uniq("inbound/raw")
	f.create(&models.InboundEmail{UserID: user, WorkspaceID: w, DomainID: dom.ID, Sender: "x@test.local", Recipients: []string{"y@test.local"},
		Source: models.InboundSource("smtp"), RawStorageKey: rawKey})

	team := &models.Team{WorkspaceID: w, Name: "t"}
	f.create(team)
	f.create(&models.TeamMember{TeamID: team.ID, UserID: user})
	form := &models.Form{WorkspaceID: w, Name: "f", PublicKey: f.uniq("pk")}
	f.create(form)
	m := &models.Message{WorkspaceID: w, FormID: form.ID, TeamID: &team.ID, ThreadToken: f.uniq("tt")}
	f.create(m)
	f.create(&models.MessageReply{MessageID: m.ID, WorkspaceID: w, Kind: models.MessageReplyKind("note")})

	prov := &models.OAuthProvider{Name: f.uniq("prov"), Type: models.OAuthProviderType("oidc"), ClientID: "c", ClientSecret: "s", WorkspaceID: w}
	f.create(prov)
	f.create(&models.OAuthAccount{UserID: user, ProviderID: prov.ID, ProviderUserID: f.uniq("ext")})
	f.create(&models.WorkspaceSSOConfig{WorkspaceID: ws.ID, ProviderID: prov.ID})

	f.tx.Model(&models.User{}).Where("id = ?", user).Update("default_workspace_id", ws.ID)
	return ws.ID, []string{attKey, rawKey}
}

func TestPurgeWorkspace(t *testing.T) {
	tx := purgeTestDB(t)
	f := purgeFixture{t: t, tx: tx, tag: "purge"}
	owner := createUser(t, tx, f.uniq("owner")+"@test.local")
	other := createUser(t, tx, f.uniq("other")+"@test.local")

	target, wantKeys := seedPurgeWorkspace(f, owner)
	keep, _ := seedPurgeWorkspace(purgeFixture{t: t, tx: tx, tag: "keep"}, other)

	var keptBefore int64
	tx.Model(&models.Email{}).Where("workspace_id = ?", keep).Count(&keptBefore)

	keys, err := PurgeWorkspace(tx, target)
	if err != nil {
		t.Fatalf("purge: %v", err)
	}
	for _, k := range wantKeys {
		if !slices.Contains(keys, k) {
			t.Errorf("blob key %s not returned; got %v", k, keys)
		}
	}

	for _, table := range workspaceTables {
		var n int64
		tx.Table(table).Where("workspace_id = ?", target).Count(&n)
		if n != 0 {
			t.Errorf("%d rows left in %s", n, table)
		}
	}
	var n int64
	tx.Model(&models.Workspace{}).Where("id = ?", target).Count(&n)
	if n != 0 {
		t.Error("workspace row left")
	}
	children := map[string]string{
		"smtp_server_daily_stats": "smtp_server_id NOT IN (SELECT id FROM smtp_servers)",
		"template_versions":       "template_id NOT IN (SELECT id FROM templates)",
		"campaign_messages":       "campaign_id NOT IN (SELECT id FROM campaigns)",
		"tracked_links":           "campaign_id NOT IN (SELECT id FROM campaigns)",
		"subscriber_list_members": "list_id NOT IN (SELECT id FROM subscriber_lists)",
		"contact_list_members":    "list_id NOT IN (SELECT id FROM contact_lists)",
		"team_members":            "team_id NOT IN (SELECT id FROM teams)",
		"o_auth_accounts":         "provider_id NOT IN (SELECT id FROM o_auth_providers)",
	}
	for table, orphan := range children {
		tx.Table(table).Where(orphan).Count(&n)
		if n != 0 {
			t.Errorf("%d orphaned rows in %s", n, table)
		}
	}
	var dflt *uint
	tx.Model(&models.User{}).Where("id = ?", owner).Select("default_workspace_id").Scan(&dflt)
	if dflt != nil {
		t.Errorf("owner's default workspace still points at %d", *dflt)
	}

	var keptAfter int64
	tx.Model(&models.Email{}).Where("workspace_id = ?", keep).Count(&keptAfter)
	tx.Model(&models.Workspace{}).Where("id = ?", keep).Count(&n)
	if keptAfter != keptBefore || n != 1 {
		t.Errorf("the other workspace lost data: emails %d -> %d, workspace rows %d", keptBefore, keptAfter, n)
	}
}

func TestDeleteAllUserDataPurgesOwnedWorkspaces(t *testing.T) {
	tx := purgeTestDB(t)
	f := purgeFixture{t: t, tx: tx, tag: "acct"}
	owner := createUser(t, tx, f.uniq("owner")+"@test.local")
	member := createUser(t, tx, f.uniq("member")+"@test.local")

	ws, wantKeys := seedPurgeWorkspace(f, owner)
	f.create(&models.WorkspaceMember{WorkspaceID: ws, UserID: member, Role: models.WorkspaceRoleEditor})
	f.create(&models.SMTPServer{UserID: member, WorkspaceID: &ws, Host: "member.test", Port: 25})

	keys, err := NewUserRepository(tx).DeleteAllUserData(owner)
	if err != nil {
		t.Fatalf("delete user: %v", err)
	}
	for _, k := range wantKeys {
		if !slices.Contains(keys, k) {
			t.Errorf("blob key %s not returned", k)
		}
	}
	var n int64
	tx.Model(&models.SMTPServer{}).Where("workspace_id = ?", ws).Count(&n)
	if n != 0 {
		t.Errorf("%d SMTP servers left in the deleted owner's workspace, including the member's", n)
	}
	tx.Model(&models.User{}).Where("id = ?", member).Count(&n)
	if n != 1 {
		t.Error("the member's account must survive the owner's deletion")
	}
}
