package model

import (
	"strings"
	"testing"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func newGroupPricingMigrationTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:group-pricing-migration-"+strings.ReplaceAll(t.Name(), "/", "-")+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(
		&GroupModel{}, &GroupModelPriceComponent{}, &GroupModelChannel{}, &GroupChannel{},
		&PlatformChannel{}, &ChannelModel{}, &ChannelModelPriceComponent{},
		&ProviderModel{}, &ProviderModelPriceComponent{}, &BillingCurrency{},
	); err != nil {
		t.Fatal(err)
	}
	return db
}

func seedGroupPricingMigrationFixture(t *testing.T, db *gorm.DB, secondInputOverride *float64, withComponents bool) {
	t.Helper()
	if err := db.Create(&[]BillingCurrency{
		{Code: BillingCurrencyCodeUSD, ChargeRate: 1_000_000, Status: BillingCurrencyStatusEnabled},
		{Code: BillingCurrencyCodeCNY, ChargeRate: 1_000_000.0 / 7.0, Status: BillingCurrencyStatusEnabled},
		{Code: BillingCurrencyCodeYYC, ChargeRate: 1, Status: BillingCurrencyStatusEnabled},
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&ProviderModel{
		Provider: "openai", Model: "gpt-test", Tags: ProviderModelTagText,
		Status: ProviderModelStatusActive, InputPrice: 1, OutputPrice: 2,
		PriceUnit: ProviderPriceUnitPer1MTokens, Currency: ProviderPriceCurrencyUSD,
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&[]PlatformChannel{
		{Id: "ch-1", Name: "channel-one", Protocol: "openai", Status: ChannelStatusEnabled},
		{Id: "ch-2", Name: "channel-two", Protocol: "openai", Status: ChannelStatusEnabled},
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&GroupModel{Group: "g1", Model: "gpt-test", Provider: "openai", Enabled: true}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&[]GroupChannel{
		{Group: "g1", ChannelId: "ch-1", Enabled: true, BillingRatio: 2},
		{Group: "g1", ChannelId: "ch-2", Enabled: true, BillingRatio: 1},
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&[]GroupModelChannel{
		{Group: "g1", Model: "gpt-test", ChannelId: "ch-1", UpstreamModel: "gpt-test", Provider: "openai", BillingRatio: 1},
		{Group: "g1", Model: "gpt-test", ChannelId: "ch-2", UpstreamModel: "gpt-test", Provider: "openai", BillingRatio: 2},
	}).Error; err != nil {
		t.Fatal(err)
	}
	secondInput := 0.0
	if secondInputOverride != nil {
		secondInput = *secondInputOverride
	}
	if err := db.Create(&[]ChannelModel{
		{ChannelId: "ch-1", Model: "gpt-test", UpstreamModel: "gpt-test", Provider: "openai", Type: ProviderModelTypeText, Selected: true, PublishEnabled: true},
		{ChannelId: "ch-2", Model: "gpt-test", UpstreamModel: "gpt-test", Provider: "openai", Type: ProviderModelTypeText, Selected: true, PublishEnabled: true,
			InputPrice: optionalPositivePrice(secondInput)},
	}).Error; err != nil {
		t.Fatal(err)
	}
	if withComponents {
		if err := db.Create(&[]ProviderModelPriceComponent{
			{Provider: "openai", Model: "gpt-test", Component: ProviderModelPriceComponentTextCacheRead,
				InputPrice: 0.5, PriceUnit: ProviderPriceUnitPer1MTokens, Currency: ProviderPriceCurrencyUSD},
		}).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Create(&[]ChannelModelPriceComponent{
			{ChannelId: "ch-2", Model: "gpt-test", Component: ProviderModelPriceComponentTextCacheRead,
				InputPrice: 0.5, PriceUnit: ProviderPriceUnitPer1MTokens, Currency: ProviderPriceCurrencyUSD, Source: "channel_override"},
		}).Error; err != nil {
			t.Fatal(err)
		}
	}
}

func optionalPositivePrice(value float64) *float64 {
	if value <= 0 {
		return nil
	}
	return &value
}

func TestMigrateGroupModelPricingToYYCConvertsRatiosAndComponents(t *testing.T) {
	db := newGroupPricingMigrationTestDB(t)
	seedGroupPricingMigrationFixture(t, db, nil, true)
	if err := db.Transaction(migrateGroupModelPricingToYYCWithDB); err != nil {
		t.Fatalf("migrate prices: %v", err)
	}
	var row GroupModel
	if err := db.Where("\"group\" = ? AND model = ?", "g1", "gpt-test").Take(&row).Error; err != nil {
		t.Fatal(err)
	}
	if !row.PricingConfigured || row.Currency != BillingCurrencyCodeYYC || row.PriceUnit != ProviderPriceUnitPer1MTokens {
		t.Fatalf("group model pricing metadata = %+v", row)
	}
	if row.InputPrice != 2_000_000 || row.OutputPrice != 4_000_000 {
		t.Fatalf("group price = input %v output %v, want 2000000/4000000", row.InputPrice, row.OutputPrice)
	}
	components := []GroupModelPriceComponent{}
	if err := db.Where("\"group\" = ? AND model = ?", "g1", "gpt-test").Find(&components).Error; err != nil {
		t.Fatal(err)
	}
	if len(components) != 1 || components[0].InputPrice != 1_000_000 || components[0].Currency != BillingCurrencyCodeYYC {
		t.Fatalf("migrated components = %+v", components)
	}
	if err := db.Transaction(migrateGroupModelPricingToYYCWithDB); err != nil {
		t.Fatalf("repeat migration should be idempotent: %v", err)
	}
	var componentCount int64
	if err := db.Model(&GroupModelPriceComponent{}).Where("\"group\" = ? AND model = ?", "g1", "gpt-test").Count(&componentCount).Error; err != nil {
		t.Fatal(err)
	}
	if componentCount != 1 {
		t.Fatalf("component count after repeated migration = %d, want 1", componentCount)
	}
}

func TestMigrateGroupModelPricingLeavesConflictingCandidateUnconfigured(t *testing.T) {
	db := newGroupPricingMigrationTestDB(t)
	secondInput := 1.5
	seedGroupPricingMigrationFixture(t, db, &secondInput, false)
	if err := db.Transaction(migrateGroupModelPricingToYYCWithDB); err != nil {
		t.Fatalf("conflicting candidate data should not stop startup migration: %v", err)
	}
	var row GroupModel
	if err := db.Where("\"group\" = ? AND model = ?", "g1", "gpt-test").Take(&row).Error; err != nil {
		t.Fatal(err)
	}
	if row.PricingConfigured {
		t.Fatalf("conflicting candidate must remain unconfigured, row = %+v", row)
	}
}

func TestMigrateGroupModelPricingIgnoresDisabledGroupChannel(t *testing.T) {
	db := newGroupPricingMigrationTestDB(t)
	secondInput := 1.5
	seedGroupPricingMigrationFixture(t, db, &secondInput, false)
	if err := db.Model(&GroupChannel{}).Where("\"group\" = ? AND channel_id = ?", "g1", "ch-2").Update("enabled", false).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Transaction(migrateGroupModelPricingToYYCWithDB); err != nil {
		t.Fatalf("disabled group channel must not affect the migrated service price: %v", err)
	}
	var row GroupModel
	if err := db.Where("\"group\" = ? AND model = ?", "g1", "gpt-test").Take(&row).Error; err != nil {
		t.Fatal(err)
	}
	if !row.PricingConfigured || row.InputPrice != 2_000_000 {
		t.Fatalf("migrated group price = %+v, want active channel price input 2000000", row)
	}
}

func TestMigrateGroupModelPricingPreservesExplicitFreeGroupWithoutSupplierPrice(t *testing.T) {
	db := newGroupPricingMigrationTestDB(t)
	seedGroupPricingMigrationFixture(t, db, nil, false)
	if err := db.Model(&GroupChannel{}).Where("\"group\" = ?", "g1").Update("billing_ratio", 0).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&ProviderModel{}).Where("provider = ? AND model = ?", "openai", "gpt-test").Updates(map[string]any{
		"input_price": 0, "output_price": 0,
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Transaction(migrateGroupModelPricingToYYCWithDB); err != nil {
		t.Fatalf("explicitly free group should migrate without supplier prices: %v", err)
	}
	var row GroupModel
	if err := db.Where("\"group\" = ? AND model = ?", "g1", "gpt-test").Take(&row).Error; err != nil {
		t.Fatal(err)
	}
	if !row.PricingConfigured || row.InputPrice != 0 || row.OutputPrice != 0 || row.Currency != BillingCurrencyCodeYYC {
		t.Fatalf("migrated free group price = %+v", row)
	}
}

func TestMigrateGroupModelPricingLeavesMissingCandidatePriceUnconfigured(t *testing.T) {
	db := newGroupPricingMigrationTestDB(t)
	seedGroupPricingMigrationFixture(t, db, nil, false)
	if err := db.Model(&ProviderModel{}).Where("provider = ? AND model = ?", "openai", "gpt-test").Updates(map[string]any{
		"input_price":  0,
		"output_price": 0,
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Transaction(migrateGroupModelPricingToYYCWithDB); err != nil {
		t.Fatalf("missing candidate price should not stop startup migration: %v", err)
	}
	var row GroupModel
	if err := db.Where("\"group\" = ? AND model = ?", "g1", "gpt-test").Take(&row).Error; err != nil {
		t.Fatal(err)
	}
	if row.PricingConfigured {
		t.Fatalf("model without a usable candidate price must remain unconfigured, row = %+v", row)
	}
}

func TestGroupPricingComponentsFromSupplierPriceSkipsRegionAndTimeWindows(t *testing.T) {
	window := &ProviderPriceWindow{TimeZone: "Asia/Shanghai", Start: "08:00", End: "18:00"}
	components, err := groupPricingComponentsFromSupplierPrice([]ProviderModelPriceComponentDetail{
		{Component: ProviderModelPriceComponentTextCacheRead, Condition: "prompt_tokens_gt=200000", InputPrice: 1, PriceUnit: ProviderPriceUnitPer1MTokens},
		{Component: ProviderModelPriceComponentText, Condition: "region=cn-east", InputPrice: 2, PriceUnit: ProviderPriceUnitPer1MTokens},
		{Component: ProviderModelPriceComponentText, Condition: "time_window=peak", PriceWindow: window, InputPrice: 3, PriceUnit: ProviderPriceUnitPer1MTokens},
		{Component: ProviderModelPriceComponentText, Condition: "time_window=off_peak", InputPrice: 4, PriceUnit: ProviderPriceUnitPer1MTokens},
		{Component: ProviderModelPriceComponentRealtimeText, InputPrice: 5, PriceUnit: ProviderPriceUnitPer1MTokens},
	})
	if err != nil {
		t.Fatalf("groupPricingComponentsFromSupplierPrice: %v", err)
	}
	if len(components) != 1 || components[0].Component != ProviderModelPriceComponentTextCacheRead {
		t.Fatalf("migrated components = %#v, want only the model-usage condition", components)
	}
}

func TestGroupPricingRejectsRealtimeComponentsWithoutBillingPath(t *testing.T) {
	err := validateGroupModelPriceComponent(ProviderModelPriceComponentDetail{
		Component:  ProviderModelPriceComponentRealtimeText,
		InputPrice: 1, PriceUnit: ProviderPriceUnitPer1MTokens,
	})
	if err == nil || !strings.Contains(err.Error(), "unsupported component type") {
		t.Fatalf("realtime component validation error = %v, want unsupported component error", err)
	}
}

func TestUpdateGroupModelPricingWithDBStoresExplicitZeroAndConditions(t *testing.T) {
	db := newGroupPricingMigrationTestDB(t)
	if err := db.Create(&GroupModel{Group: "g-pricing", Model: "gpt-price-test", Enabled: true}).Error; err != nil {
		t.Fatal(err)
	}
	input := GroupModelPricingInput{
		InputPrice:  0,
		OutputPrice: 0,
		PriceUnit:   ProviderPriceUnitPer1MTokens,
		PriceComponents: []ProviderModelPriceComponentDetail{{
			Component:  ProviderModelPriceComponentTextCacheRead,
			Condition:  "prompt_tokens_gt=200000",
			InputPrice: 1.25,
			PriceUnit:  ProviderPriceUnitPer1MTokens,
		}},
	}
	if err := UpdateGroupModelPricingWithDB(db, "g-pricing", "gpt-price-test", input); err != nil {
		t.Fatalf("save pricing: %v", err)
	}
	pricing, err := ResolveGroupModelPricingWithDB(db, "g-pricing", "gpt-price-test")
	if err != nil {
		t.Fatalf("resolve pricing: %v", err)
	}
	if pricing.Currency != BillingCurrencyCodeYYC || pricing.InputPrice != 0 || pricing.OutputPrice != 0 || len(pricing.PriceComponents) != 1 {
		t.Fatalf("resolved pricing = %#v", pricing)
	}
	if err := UpdateGroupModelPricingWithDB(db, "g-pricing", "gpt-price-test", GroupModelPricingInput{
		InputPrice: 2, OutputPrice: 3, PriceUnit: ProviderPriceUnitPer1MTokens,
	}); err != nil {
		t.Fatalf("replace pricing: %v", err)
	}
	pricing, err = ResolveGroupModelPricingWithDB(db, "g-pricing", "gpt-price-test")
	if err != nil {
		t.Fatalf("resolve replaced pricing: %v", err)
	}
	if pricing.InputPrice != 2 || pricing.OutputPrice != 3 || len(pricing.PriceComponents) != 0 {
		t.Fatalf("replaced pricing = %#v", pricing)
	}
}

func TestUpdateGroupModelPricingRejectsSupplierRegionCondition(t *testing.T) {
	db := newGroupPricingMigrationTestDB(t)
	if err := db.Create(&GroupModel{Group: "g-pricing", Model: "gpt-price-test", Enabled: true}).Error; err != nil {
		t.Fatal(err)
	}
	err := UpdateGroupModelPricingWithDB(db, "g-pricing", "gpt-price-test", GroupModelPricingInput{
		PriceUnit: ProviderPriceUnitPer1MTokens,
		PriceComponents: []ProviderModelPriceComponentDetail{{
			Component:  ProviderModelPriceComponentText,
			Condition:  "region=cn-east",
			InputPrice: 1,
			PriceUnit:  ProviderPriceUnitPer1MTokens,
		}},
	})
	if err == nil || !strings.Contains(err.Error(), "not available for group pricing") {
		t.Fatalf("region condition error = %v", err)
	}
}

func TestDeleteGroupCatalogWithDBRemovesGroupModelPriceComponents(t *testing.T) {
	db := newGroupPricingMigrationTestDB(t)
	if err := db.AutoMigrate(&User{}, &GroupCatalog{}); err != nil {
		t.Fatalf("migrate group deletion dependencies: %v", err)
	}
	if err := db.Create(&GroupCatalog{Id: "g-delete", Name: "g-delete", Enabled: true}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&GroupModel{Group: "g-delete", Model: "gpt-delete", Enabled: true}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&GroupModelPriceComponent{
		Group: "g-delete", Model: "gpt-delete", Component: ProviderModelPriceComponentTextCacheRead,
		InputPrice: 1, PriceUnit: ProviderPriceUnitPer1MTokens, Currency: BillingCurrencyCodeYYC,
	}).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := deleteGroupCatalogWithDB(db, "g-delete"); err != nil {
		t.Fatalf("delete group: %v", err)
	}
	var count int64
	if err := db.Model(&GroupModelPriceComponent{}).Where("\"group\" = ?", "g-delete").Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("orphaned group price components = %d, want 0", count)
	}
}
