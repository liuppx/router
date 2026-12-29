package model

import (
	"testing"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestMigrateBillingCostQuoteSettingKeysPreservesValues(t *testing.T) {
	for _, test := range []struct {
		name         string
		legacyKey    string
		currentKey   string
		legacyValue  string
		currentValue string
		wantValue    string
	}{
		{
			name:      "enabled flag is renamed",
			legacyKey: "BillingServiceCostRateFloorEnabled", currentKey: "BillingServiceCostQuoteSyncEnabled",
			legacyValue: "true", wantValue: "true",
		},
		{
			name:      "freshness window is renamed",
			legacyKey: "BillingServiceCostRateFloorTTLSeconds", currentKey: "BillingServiceCostQuoteFreshnessSeconds",
			legacyValue: "900", wantValue: "900",
		},
		{
			name:      "current setting wins when both exist",
			legacyKey: "BillingServiceCostRateFloorEnabled", currentKey: "BillingServiceCostQuoteSyncEnabled",
			legacyValue: "false", currentValue: "true", wantValue: "true",
		},
		{
			name:      "legacy setting is removed when current setting exists",
			legacyKey: "BillingServiceCostRateFloorTTLSeconds", currentKey: "BillingServiceCostQuoteFreshnessSeconds",
			legacyValue: "900", currentValue: "1200", wantValue: "1200",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
			if err != nil {
				t.Fatal(err)
			}
			if err := db.AutoMigrate(&Option{}); err != nil {
				t.Fatal(err)
			}
			if test.legacyValue != "" {
				if err := db.Create(&Option{Key: test.legacyKey, Value: test.legacyValue}).Error; err != nil {
					t.Fatal(err)
				}
			}
			if test.currentValue != "" {
				if err := db.Create(&Option{Key: test.currentKey, Value: test.currentValue}).Error; err != nil {
					t.Fatal(err)
				}
			}
			if err := migrateBillingCostQuoteSettingKeysWithDB(db); err != nil {
				t.Fatalf("migrate setting keys: %v", err)
			}

			var current Option
			if err := db.Where("key = ?", test.currentKey).Take(&current).Error; err != nil {
				t.Fatalf("read current setting: %v", err)
			}
			if current.Value != test.wantValue {
				t.Fatalf("current value = %q, want %q", current.Value, test.wantValue)
			}
			var legacyCount int64
			if err := db.Model(&Option{}).Where("key = ?", test.legacyKey).Count(&legacyCount).Error; err != nil {
				t.Fatal(err)
			}
			if legacyCount != 0 {
				t.Fatalf("legacy setting row count = %d, want 0", legacyCount)
			}
		})
	}
}

func TestMigrateBillingCostQuoteSettingKeysAllowsMissingSettingsTable(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := migrateBillingCostQuoteSettingKeysWithDB(db); err != nil {
		t.Fatalf("migrate without settings table: %v", err)
	}
}
