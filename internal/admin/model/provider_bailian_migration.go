package model

import (
	"fmt"
	"reflect"
	"strings"

	"gorm.io/gorm"
)

const (
	legacyQwenProviderID = "qwen"
	canonicalBaiLianID   = "bailian"
)

// migrateQwenProviderToBailianWithDB changes the provider identifier while
// preserving official model IDs such as qwen3.8-max.
func migrateQwenProviderToBailianWithDB(tx *gorm.DB) error {
	if tx == nil {
		return fmt.Errorf("database handle is nil")
	}
	if tx.Migrator().HasTable(&Provider{}) {
		if err := migrateBaiLianProviderRow(tx); err != nil {
			return err
		}
	}
	if tx.Migrator().HasTable(&ProviderModel{}) {
		if err := migrateBaiLianProviderModels(tx); err != nil {
			return err
		}
	}
	if tx.Migrator().HasTable(&ProviderModelPriceComponent{}) {
		if err := migrateBaiLianPriceComponents(tx); err != nil {
			return err
		}
	}

	for _, table := range []string{
		ChannelModelsTableName,
		GroupModelsTableName,
		GroupModelChannelsTableName,
		EventLogsTableName,
		UserTasksTableName,
	} {
		if err := migrateProviderColumnToBaiLian(tx, table, "provider"); err != nil {
			return err
		}
	}
	for _, table := range []string{
		ServicePackagesTableName,
		UserPackageSubscriptionsTableName,
	} {
		if err := migrateProviderColumnToBaiLian(tx, table, "scope_provider"); err != nil {
			return err
		}
	}
	return migrateUsageCounterProviderScope(tx)
}

func migrateBaiLianProviderRow(tx *gorm.DB) error {
	legacy := Provider{}
	err := tx.Where("id = ?", legacyQwenProviderID).First(&legacy).Error
	if err == gorm.ErrRecordNotFound {
		return nil
	}
	if err != nil {
		return err
	}

	canonical := Provider{}
	err = tx.Where("id = ?", canonicalBaiLianID).First(&canonical).Error
	if err == gorm.ErrRecordNotFound {
		return tx.Model(&Provider{}).
			Where("id = ?", legacyQwenProviderID).
			Updates(map[string]any{"id": canonicalBaiLianID, "name": "BaiLian"}).Error
	}
	if err != nil {
		return err
	}
	if providerMetadataConflicts(legacy, canonical) {
		return fmt.Errorf("provider migration conflict between %q and %q", legacyQwenProviderID, canonicalBaiLianID)
	}

	updates := map[string]any{"name": "BaiLian"}
	if canonical.BaseURL == "" {
		updates["base_url"] = legacy.BaseURL
	}
	if canonical.OfficialURL == "" {
		updates["official_url"] = legacy.OfficialURL
	}
	if canonical.PricingURL == "" {
		updates["pricing_url"] = legacy.PricingURL
	}
	if canonical.SortOrder == 0 {
		updates["sort_order"] = legacy.SortOrder
	}
	if canonical.Source == "" {
		updates["source"] = legacy.Source
	}
	if canonical.CreatedAt == 0 || (legacy.CreatedAt > 0 && legacy.CreatedAt < canonical.CreatedAt) {
		updates["created_at"] = legacy.CreatedAt
	}
	if legacy.UpdatedAt > canonical.UpdatedAt {
		updates["updated_at"] = legacy.UpdatedAt
	}
	if err := tx.Model(&Provider{}).Where("id = ?", canonicalBaiLianID).Updates(updates).Error; err != nil {
		return err
	}
	return tx.Delete(&legacy).Error
}

func providerMetadataConflicts(legacy, canonical Provider) bool {
	return differentNonEmpty(legacy.BaseURL, canonical.BaseURL) ||
		differentNonEmpty(legacy.OfficialURL, canonical.OfficialURL) ||
		differentNonEmpty(legacy.PricingURL, canonical.PricingURL)
}

func migrateBaiLianProviderModels(tx *gorm.DB) error {
	rows := make([]ProviderModel, 0)
	if err := tx.Where("provider = ?", legacyQwenProviderID).Find(&rows).Error; err != nil {
		return err
	}
	for _, legacy := range rows {
		canonical := ProviderModel{}
		err := tx.Where("provider = ? AND model = ?", canonicalBaiLianID, legacy.Model).First(&canonical).Error
		if err == gorm.ErrRecordNotFound {
			if err := tx.Model(&ProviderModel{}).
				Where("provider = ? AND model = ?", legacyQwenProviderID, legacy.Model).
				Update("provider", canonicalBaiLianID).Error; err != nil {
				return err
			}
			continue
		}
		if err != nil {
			return err
		}
		legacy.Provider = canonicalBaiLianID
		canonical.Provider = canonicalBaiLianID
		legacy.UpdatedAt = 0
		canonical.UpdatedAt = 0
		if !reflect.DeepEqual(legacy, canonical) {
			return fmt.Errorf("provider model migration conflict for %q", legacy.Model)
		}
		if err := tx.Where("provider = ? AND model = ?", legacyQwenProviderID, legacy.Model).
			Delete(&ProviderModel{}).Error; err != nil {
			return err
		}
	}
	return nil
}

func migrateBaiLianPriceComponents(tx *gorm.DB) error {
	rows := make([]ProviderModelPriceComponent, 0)
	if err := tx.Where("provider = ?", legacyQwenProviderID).Find(&rows).Error; err != nil {
		return err
	}
	for _, legacy := range rows {
		canonical := ProviderModelPriceComponent{}
		err := tx.Where(
			"provider = ? AND model = ? AND component = ? AND condition = ?",
			canonicalBaiLianID,
			legacy.Model,
			legacy.Component,
			legacy.Condition,
		).First(&canonical).Error
		if err == gorm.ErrRecordNotFound {
			if err := tx.Model(&ProviderModelPriceComponent{}).
				Where(
					"provider = ? AND model = ? AND component = ? AND condition = ?",
					legacyQwenProviderID,
					legacy.Model,
					legacy.Component,
					legacy.Condition,
				).Update("provider", canonicalBaiLianID).Error; err != nil {
				return err
			}
			continue
		}
		if err != nil {
			return err
		}
		legacy.Provider = canonicalBaiLianID
		canonical.Provider = canonicalBaiLianID
		legacy.UpdatedAt = 0
		canonical.UpdatedAt = 0
		if !reflect.DeepEqual(legacy, canonical) {
			return fmt.Errorf("provider price component migration conflict for %q/%q/%q", legacy.Model, legacy.Component, legacy.Condition)
		}
		if err := tx.Where(
			"provider = ? AND model = ? AND component = ? AND condition = ?",
			legacyQwenProviderID,
			legacy.Model,
			legacy.Component,
			legacy.Condition,
		).Delete(&ProviderModelPriceComponent{}).Error; err != nil {
			return err
		}
	}
	return nil
}

func migrateProviderColumnToBaiLian(tx *gorm.DB, table, column string) error {
	if !tx.Migrator().HasTable(table) || !tx.Migrator().HasColumn(table, column) {
		return nil
	}
	return tx.Table(table).Where(column+" = ?", legacyQwenProviderID).
		Update(column, canonicalBaiLianID).Error
}

func migrateUsageCounterProviderScope(tx *gorm.DB) error {
	table := UserPackageUsageCountersTableName
	if !tx.Migrator().HasTable(table) || !tx.Migrator().HasColumn(table, "scope_provider") {
		return nil
	}
	var conflicts int64
	err := tx.Table(table+" AS legacy").
		Joins("JOIN "+table+" AS canonical ON "+
			"canonical.subscription_id = legacy.subscription_id AND "+
			"canonical.metric = legacy.metric AND "+
			"canonical.scope_type = legacy.scope_type AND "+
			"canonical.scope_model = legacy.scope_model AND "+
			"canonical.scope_endpoint = legacy.scope_endpoint AND "+
			"canonical.period_type = legacy.period_type AND "+
			"canonical.period_key = legacy.period_key").
		Where("legacy.scope_provider = ? AND canonical.scope_provider = ?", legacyQwenProviderID, canonicalBaiLianID).
		Count(&conflicts).Error
	if err != nil {
		return err
	}
	if conflicts > 0 {
		return fmt.Errorf("provider scope migration conflict in %s", table)
	}
	return migrateProviderColumnToBaiLian(tx, table, "scope_provider")
}

func differentNonEmpty(left, right string) bool {
	return strings.TrimSpace(left) != "" && strings.TrimSpace(right) != "" && left != right
}
