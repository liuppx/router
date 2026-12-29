package model

import (
	"errors"
	"fmt"

	"gorm.io/gorm"
)

func migrateBillingCostQuoteSettingKeysWithDB(db *gorm.DB) error {
	if db == nil {
		return fmt.Errorf("database handle is nil")
	}
	if !db.Migrator().HasTable(&Option{}) {
		return nil
	}
	for _, pair := range [][2]string{
		{"BillingServiceCostRateFloorEnabled", "BillingServiceCostQuoteSyncEnabled"},
		{"BillingServiceCostRateFloorTTLSeconds", "BillingServiceCostQuoteFreshnessSeconds"},
	} {
		legacyKey, currentKey := pair[0], pair[1]
		var legacy Option
		legacyErr := db.Where("key = ?", legacyKey).Take(&legacy).Error
		if legacyErr != nil && !errors.Is(legacyErr, gorm.ErrRecordNotFound) {
			return fmt.Errorf("read legacy billing cost quote setting %s: %w", legacyKey, legacyErr)
		}
		if errors.Is(legacyErr, gorm.ErrRecordNotFound) {
			continue
		}

		var current Option
		currentErr := db.Where("key = ?", currentKey).Take(&current).Error
		if currentErr != nil && !errors.Is(currentErr, gorm.ErrRecordNotFound) {
			return fmt.Errorf("read billing cost quote setting %s: %w", currentKey, currentErr)
		}
		if errors.Is(currentErr, gorm.ErrRecordNotFound) {
			if err := db.Create(&Option{Key: currentKey, Value: legacy.Value}).Error; err != nil {
				return fmt.Errorf("copy billing cost quote setting %s to %s: %w", legacyKey, currentKey, err)
			}
		}
		if err := db.Delete(&Option{}, "key = ?", legacyKey).Error; err != nil {
			return fmt.Errorf("remove legacy billing cost quote setting %s: %w", legacyKey, err)
		}
	}
	return nil
}
