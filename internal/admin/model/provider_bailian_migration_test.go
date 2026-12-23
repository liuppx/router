package model

import (
	"strings"
	"testing"
)

func TestMigrateQwenProviderToBailianWithDB(t *testing.T) {
	db := newProviderMigrationTestDB(t)
	if err := db.AutoMigrate(&Provider{}, &ProviderModel{}, &ProviderModelPriceComponent{}); err != nil {
		t.Fatalf("auto migrate provider tables: %v", err)
	}
	if err := db.Exec(`CREATE TABLE channel_models (channel_id text, model text, provider text)`).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`CREATE TABLE group_models ("group" text, model text, provider text)`).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`CREATE TABLE group_model_channels ("group" text, model text, channel_id text, provider text)`).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`CREATE TABLE event_logs (id text, provider text)`).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`CREATE TABLE user_tasks (task_id text, provider text)`).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`CREATE TABLE service_packages (id text, scope_provider text)`).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`CREATE TABLE user_package_subscriptions (id text, scope_provider text)`).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`CREATE TABLE user_package_usage_counters (
		id text, subscription_id text, metric text, scope_type text, scope_provider text,
		scope_model text, scope_endpoint text, period_type text, period_key text
	)`).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`CREATE TABLE fx_market_rates (provider text)`).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`CREATE TABLE topup_orders (provider_name text)`).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&Provider{
		Id:          legacyQwenProviderID,
		Name:        "QianWen",
		BaseURL:     "https://dashscope.aliyuncs.com",
		OfficialURL: "https://help.aliyun.com/zh/model-studio/models",
		PricingURL:  "https://help.aliyun.com/zh/model-studio/model-pricing",
		Source:      "migration",
		CreatedAt:   10,
		UpdatedAt:   20,
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&ProviderModel{
		Provider:  legacyQwenProviderID,
		Model:     "qwen3.8-max",
		Tags:      ProviderModelTagText,
		Status:    ProviderModelStatusActive,
		Source:    "migration",
		UpdatedAt: 10,
	}).Error; err != nil {
		t.Fatal(err)
	}
	priceComponent := ProviderModelPriceComponent{
		Provider:    legacyQwenProviderID,
		Model:       "qwen3.8-max",
		Component:   ProviderModelPriceComponentText,
		InputPrice:  0.002,
		OutputPrice: 0.006,
		PriceUnit:   ProviderPriceUnitPer1MTokens,
		Currency:    ProviderPriceCurrencyUSD,
		Source:      "migration",
		UpdatedAt:   10,
	}
	if err := db.Create(&priceComponent).Error; err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{
		`INSERT INTO channel_models VALUES ('channel-1', 'qwen3.8-max', 'qwen')`,
		`INSERT INTO group_models VALUES ('group-1', 'qwen3.8-max', 'qwen')`,
		`INSERT INTO group_model_channels VALUES ('group-1', 'qwen3.8-max', 'channel-1', 'qwen')`,
		`INSERT INTO event_logs VALUES ('log-1', 'qwen')`,
		`INSERT INTO user_tasks VALUES ('task-1', 'qwen')`,
		`INSERT INTO service_packages VALUES ('package-1', 'qwen')`,
		`INSERT INTO user_package_subscriptions VALUES ('subscription-1', 'qwen')`,
		`INSERT INTO user_package_usage_counters VALUES ('counter-1', 'sub-1', 'yyc', 'provider', 'qwen', '', '', 'none', '')`,
		`INSERT INTO fx_market_rates VALUES ('qwen')`,
		`INSERT INTO topup_orders VALUES ('qwen')`,
	} {
		if err := db.Exec(statement).Error; err != nil {
			t.Fatalf("seed migration fixture: %v", err)
		}
	}

	migration := versionedMigration{
		Version: "test_rename_qwen_provider_to_bailian",
		Up:      migrateQwenProviderToBailianWithDB,
	}
	if err := runVersionedMigrations(db, migrationScopeMain, []versionedMigration{migration}); err != nil {
		t.Fatalf("run provider migration: %v", err)
	}
	if err := migrateQwenProviderToBailianWithDB(db); err != nil {
		t.Fatalf("repeat provider migration: %v", err)
	}

	var provider Provider
	if err := db.First(&provider, "id = ?", canonicalBaiLianID).Error; err != nil {
		t.Fatalf("load canonical provider: %v", err)
	}
	if provider.Name != "BaiLian" || provider.BaseURL != "https://dashscope.aliyuncs.com" {
		t.Fatalf("migrated provider = %#v", provider)
	}
	var model ProviderModel
	if err := db.First(&model, "provider = ? AND model = ?", canonicalBaiLianID, "qwen3.8-max").Error; err != nil {
		t.Fatalf("load migrated provider model: %v", err)
	}
	if model.Model != "qwen3.8-max" {
		t.Fatalf("official model ID changed to %q", model.Model)
	}
	var component ProviderModelPriceComponent
	if err := db.First(&component, "provider = ? AND model = ?", canonicalBaiLianID, "qwen3.8-max").Error; err != nil {
		t.Fatalf("load migrated price component: %v", err)
	}
	if component.InputPrice != priceComponent.InputPrice || component.OutputPrice != priceComponent.OutputPrice {
		t.Fatalf("migrated price component = %#v", component)
	}

	assertProvider := func(table, column, where string, args ...any) {
		t.Helper()
		var actual string
		if err := db.Table(table).Select(column).Where(where, args...).Scan(&actual).Error; err != nil {
			t.Fatalf("read %s.%s: %v", table, column, err)
		}
		if actual != canonicalBaiLianID {
			t.Fatalf("%s.%s=%q, want %q", table, column, actual, canonicalBaiLianID)
		}
	}
	assertProvider(ChannelModelsTableName, "provider", "channel_id = ?", "channel-1")
	assertProvider(GroupModelsTableName, "provider", `"group" = ? AND model = ?`, "group-1", "qwen3.8-max")
	assertProvider(GroupModelChannelsTableName, "provider", `"group" = ? AND model = ?`, "group-1", "qwen3.8-max")
	assertProvider(EventLogsTableName, "provider", "id = ?", "log-1")
	assertProvider(UserTasksTableName, "provider", "task_id = ?", "task-1")
	assertProvider(ServicePackagesTableName, "scope_provider", "id = ?", "package-1")
	assertProvider(UserPackageSubscriptionsTableName, "scope_provider", "id = ?", "subscription-1")
	assertProvider(UserPackageUsageCountersTableName, "scope_provider", "id = ?", "counter-1")

	var fxProvider, paymentProvider string
	if err := db.Table("fx_market_rates").Select("provider").Scan(&fxProvider).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Table("topup_orders").Select("provider_name").Scan(&paymentProvider).Error; err != nil {
		t.Fatal(err)
	}
	if fxProvider != legacyQwenProviderID || paymentProvider != legacyQwenProviderID {
		t.Fatalf("unrelated provider fields changed, fx=%q payment=%q", fxProvider, paymentProvider)
	}
}

func TestMigrateQwenProviderToBailianRejectsConflictingModelRows(t *testing.T) {
	db := newProviderMigrationTestDB(t)
	if err := db.AutoMigrate(&Provider{}, &ProviderModel{}); err != nil {
		t.Fatal(err)
	}
	for _, provider := range []Provider{
		{Id: legacyQwenProviderID, Name: "QianWen", BaseURL: "https://dashscope.aliyuncs.com"},
		{Id: canonicalBaiLianID, Name: "BaiLian", BaseURL: "https://dashscope.aliyuncs.com"},
	} {
		if err := db.Create(&provider).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, row := range []ProviderModel{
		{Provider: legacyQwenProviderID, Model: "qwen3.8-max", Tags: ProviderModelTagText, Source: "manual"},
		{Provider: canonicalBaiLianID, Model: "qwen3.8-max", Tags: ProviderModelTagText, Source: "migration"},
	} {
		if err := db.Create(&row).Error; err != nil {
			t.Fatal(err)
		}
	}

	err := runVersionedMigrations(db, migrationScopeMain, []versionedMigration{{
		Version: "test_reject_conflicting_qwen_provider_rows",
		Up:      migrateQwenProviderToBailianWithDB,
	}})
	if err == nil || !strings.Contains(err.Error(), "provider model migration conflict") {
		t.Fatalf("migration error=%v, want provider model conflict", err)
	}
	for _, id := range []string{legacyQwenProviderID, canonicalBaiLianID} {
		var count int64
		if err := db.Model(&Provider{}).Where("id = ?", id).Count(&count).Error; err != nil {
			t.Fatal(err)
		}
		if count != 1 {
			t.Fatalf("provider %q count=%d after rollback, want 1", id, count)
		}
	}
}

func TestProviderMigrationSeedsCanonicalizeQwenAlias(t *testing.T) {
	db := newProviderMigrationTestDB(t)
	if err := upsertProviderMigrationProvidersWithDB(db, "qwen"); err != nil {
		t.Fatalf("upsert legacy alias: %v", err)
	}
	var canonicalCount, legacyCount int64
	if err := db.Model(&Provider{}).Where("id = ?", canonicalBaiLianID).Count(&canonicalCount).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&Provider{}).Where("id = ?", legacyQwenProviderID).Count(&legacyCount).Error; err != nil {
		t.Fatal(err)
	}
	if canonicalCount != 1 || legacyCount != 0 {
		t.Fatalf("provider counts canonical=%d legacy=%d, want 1/0", canonicalCount, legacyCount)
	}
}

func TestMigrateQwenProviderToBailianLogDatabase(t *testing.T) {
	db := newProviderMigrationTestDB(t)
	if err := db.Exec(`CREATE TABLE event_logs (id text PRIMARY KEY, provider text)`).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`INSERT INTO event_logs VALUES ('log-1', 'qwen')`).Error; err != nil {
		t.Fatal(err)
	}

	if err := runVersionedMigrations(db, migrationScopeLog, []versionedMigration{{
		Version: "test_rename_qwen_provider_to_bailian_log",
		Up:      migrateQwenProviderToBailianWithDB,
	}}); err != nil {
		t.Fatalf("run log provider migration: %v", err)
	}

	var provider string
	if err := db.Table(EventLogsTableName).Select("provider").Where("id = ?", "log-1").Scan(&provider).Error; err != nil {
		t.Fatal(err)
	}
	if provider != canonicalBaiLianID {
		t.Fatalf("event log provider=%q, want %q", provider, canonicalBaiLianID)
	}
}

func TestMigrateQwenProviderToBailianRejectsConflictingUsageCounters(t *testing.T) {
	db := newProviderMigrationTestDB(t)
	if err := db.Exec(`CREATE TABLE user_package_usage_counters (
		id text PRIMARY KEY, subscription_id text, metric text, scope_type text, scope_provider text,
		scope_model text, scope_endpoint text, period_type text, period_key text
	)`).Error; err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{
		`INSERT INTO user_package_usage_counters VALUES ('legacy', 'sub-1', 'yyc', 'provider', 'qwen', '', '', 'none', '')`,
		`INSERT INTO user_package_usage_counters VALUES ('canonical', 'sub-1', 'yyc', 'provider', 'bailian', '', '', 'none', '')`,
	} {
		if err := db.Exec(statement).Error; err != nil {
			t.Fatal(err)
		}
	}

	err := migrateQwenProviderToBailianWithDB(db)
	if err == nil || !strings.Contains(err.Error(), "provider scope migration conflict") {
		t.Fatalf("migration error=%v, want provider scope conflict", err)
	}
	var legacyProvider string
	if err := db.Table(UserPackageUsageCountersTableName).Select("scope_provider").Where("id = ?", "legacy").Scan(&legacyProvider).Error; err != nil {
		t.Fatal(err)
	}
	if legacyProvider != legacyQwenProviderID {
		t.Fatalf("legacy usage counter provider=%q, want unchanged %q", legacyProvider, legacyQwenProviderID)
	}
}
