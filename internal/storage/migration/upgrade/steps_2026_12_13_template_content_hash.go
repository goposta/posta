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

package upgrade

import (
	"fmt"

	"github.com/goposta/posta/internal/models"
	"gorm.io/gorm"
)

// applyTemplateContentHash fills content_hash for versions created before it existed; the repositories keep it current after that.
func applyTemplateContentHash(tx *gorm.DB) error {
	var versions []models.TemplateVersion
	return tx.Model(&models.TemplateVersion{}).Select("id", "style_sheet_id").Where("content_hash = ''").
		FindInBatches(&versions, 200, func(batch *gorm.DB, _ int) error {
			ids := make([]uint, 0, len(versions))
			sheetIDs := map[uint]bool{}
			for _, v := range versions {
				ids = append(ids, v.ID)
				if v.StyleSheetID != nil {
					sheetIDs[*v.StyleSheetID] = true
				}
			}
			names := map[uint]string{}
			if len(sheetIDs) > 0 {
				var sheets []models.StyleSheet
				keys := make([]uint, 0, len(sheetIDs))
				for id := range sheetIDs {
					keys = append(keys, id)
				}
				if err := tx.Select("id", "name").Where("id IN ?", keys).Find(&sheets).Error; err != nil {
					return err
				}
				for _, s := range sheets {
					names[s.ID] = s.Name
				}
			}
			var locs []models.TemplateLocalization
			if err := tx.Select("version_id", "language", "subject_template", "html_template", "text_template").
				Where("version_id IN ?", ids).Find(&locs).Error; err != nil {
				return err
			}
			byVersion := map[uint][]models.TemplateLocalization{}
			for _, l := range locs {
				byVersion[l.VersionID] = append(byVersion[l.VersionID], l)
			}
			for _, v := range versions {
				sheet := ""
				if v.StyleSheetID != nil {
					sheet = names[*v.StyleSheetID]
				}
				hash := models.TemplateContentHash(sheet, byVersion[v.ID])
				if err := tx.Model(&models.TemplateVersion{}).Where("id = ?", v.ID).UpdateColumn("content_hash", hash).Error; err != nil {
					return fmt.Errorf("hash template version %d: %w", v.ID, err)
				}
			}
			return nil
		}).Error
}
