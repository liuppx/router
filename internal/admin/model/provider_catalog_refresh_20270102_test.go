package model

import "testing"

func TestProviderCatalogRefresh20270102DeepgramPricing(t *testing.T) {
	details := providerMigrationDetailsByProvider(t)["deepgram"]

	nova3, ok := details["nova-3"]
	if !ok {
		t.Fatal("deepgram/nova-3 missing from merged catalog")
	}
	if nova3.Status != ProviderModelStatusActive || nova3.IsDeleted ||
		nova3.InputPrice != 0.0048 || nova3.OutputPrice != 0 ||
		nova3.PriceUnit != ProviderPriceUnitPerMinute || nova3.Currency != ProviderPriceCurrencyUSD {
		t.Fatalf("deepgram/nova-3 lifecycle or pricing = %#v", nova3)
	}
	if !ProviderModelTagsContain(nova3.Tags, ProviderModelTagNativeAdapterRequired) || len(nova3.SupportedEndpoints) != 0 {
		t.Fatalf("deepgram/nova-3 must remain native-adapter-only: %#v", nova3)
	}
	if nova3.Source != "migration" || nova3.SourceURL != "https://deepgram.com/pricing" || len(nova3.PriceComponents) != 0 {
		t.Fatalf("deepgram/nova-3 source or components = %#v", nova3)
	}

	for _, testCase := range []struct {
		model  string
		status string
		input  float64
	}{
		{"nova-2", ProviderModelStatusDeprecated, 0.0058333333},
		{"flux-general-en", ProviderModelStatusActive, 0.0065},
		{"flux-general-multi", ProviderModelStatusActive, 0.0078333333},
	} {
		got, exists := details[testCase.model]
		if !exists {
			t.Fatalf("deepgram/%s missing from merged catalog", testCase.model)
		}
		if got.Status != testCase.status || got.InputPrice != testCase.input ||
			got.PriceUnit != ProviderPriceUnitPerMinute || got.Currency != ProviderPriceCurrencyUSD {
			t.Fatalf("deepgram/%s changed unexpectedly: %#v", testCase.model, got)
		}
	}
}

func TestProviderCatalogRefresh20270102MigrationIsIdempotent(t *testing.T) {
	const version = "202701021510_refresh_deepgram_catalog"
	versions, err := configuredMigrationVersions(mainVersionedMigrations())
	if err != nil {
		t.Fatalf("main migration versions invalid: %v", err)
	}
	count := 0
	for _, candidate := range versions {
		if candidate == version {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("Deepgram catalog refresh migration registered %d times, want 1", count)
	}

	db := newProviderMigrationTestDB(t)
	if err := db.AutoMigrate(&ProviderModel{}, &ProviderModelPriceComponent{}); err != nil {
		t.Fatal(err)
	}
	for _, row := range []ProviderModel{
		{
			Provider: "deepgram", Model: "manual-unrelated-transcription", Tags: ProviderModelTypeAudio,
			Status: ProviderModelStatusActive, Source: "manual", InputPrice: 42,
			PriceUnit: ProviderPriceUnitPerMinute, Currency: ProviderPriceCurrencyUSD,
		},
		{
			Provider: "amazon-nova", Model: "manual-unrelated-text", Tags: ProviderModelTypeText,
			Status: ProviderModelStatusActive, Source: "manual", InputPrice: 21,
			PriceUnit: ProviderPriceUnitPer1KTokens, Currency: ProviderPriceCurrencyUSD,
		},
	} {
		if err := db.Create(&row).Error; err != nil {
			t.Fatal(err)
		}
	}

	var migration *versionedMigration
	for _, candidate := range mainVersionedMigrations() {
		if candidate.Version == version {
			current := candidate
			migration = &current
			break
		}
	}
	if migration == nil {
		t.Fatal("Deepgram catalog refresh migration is not registered")
	}
	for range 2 {
		if err := runVersionedMigrations(db, migrationScopeMain, []versionedMigration{*migration}); err != nil {
			t.Fatalf("apply Deepgram catalog refresh: %v", err)
		}
	}
	if err := migration.Up(db); err != nil {
		t.Fatalf("reapply Deepgram catalog refresh: %v", err)
	}

	var nova3 ProviderModel
	if err := db.First(&nova3, "provider = ? AND model = ?", "deepgram", "nova-3").Error; err != nil {
		t.Fatalf("load deepgram/nova-3: %v", err)
	}
	if nova3.InputPrice != 0.0048 || nova3.OutputPrice != 0 ||
		nova3.PriceUnit != ProviderPriceUnitPerMinute || nova3.Currency != ProviderPriceCurrencyUSD ||
		nova3.Status != ProviderModelStatusActive || nova3.IsDeleted ||
		nova3.Source != "migration" || nova3.SourceURL != "https://deepgram.com/pricing" {
		t.Fatalf("deepgram/nova-3 stored entry = %#v", nova3)
	}

	var firstModelCount, firstComponentCount, secondModelCount, secondComponentCount int64
	if err := db.Model(&ProviderModel{}).Where("provider = ?", "deepgram").Count(&firstModelCount).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&ProviderModelPriceComponent{}).Where("provider = ?", "deepgram").Count(&firstComponentCount).Error; err != nil {
		t.Fatal(err)
	}
	if err := migration.Up(db); err != nil {
		t.Fatalf("reapply Deepgram catalog refresh again: %v", err)
	}
	if err := db.Model(&ProviderModel{}).Where("provider = ?", "deepgram").Count(&secondModelCount).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&ProviderModelPriceComponent{}).Where("provider = ?", "deepgram").Count(&secondComponentCount).Error; err != nil {
		t.Fatal(err)
	}
	if firstModelCount != secondModelCount || firstComponentCount != secondComponentCount {
		t.Fatalf("Deepgram refresh not idempotent: models %d->%d, components %d->%d", firstModelCount, secondModelCount, firstComponentCount, secondComponentCount)
	}
	if firstModelCount != 5 || firstComponentCount != 0 {
		t.Fatalf("Deepgram rows = %d model(s), %d component(s), want 5 and 0", firstModelCount, firstComponentCount)
	}

	var manualDeepgram ProviderModel
	if err := db.First(&manualDeepgram, "provider = ? AND model = ?", "deepgram", "manual-unrelated-transcription").Error; err != nil {
		t.Fatal(err)
	}
	if manualDeepgram.InputPrice != 42 || manualDeepgram.Source != "manual" {
		t.Fatalf("Deepgram refresh changed manual row: %#v", manualDeepgram)
	}
	var manualAmazonNova ProviderModel
	if err := db.First(&manualAmazonNova, "provider = ? AND model = ?", "amazon-nova", "manual-unrelated-text").Error; err != nil {
		t.Fatal(err)
	}
	if manualAmazonNova.InputPrice != 21 || manualAmazonNova.Source != "manual" {
		t.Fatalf("Deepgram refresh changed Amazon Nova row: %#v", manualAmazonNova)
	}
	if db.Migrator().HasTable(&ChannelModel{}) || db.Migrator().HasTable(&ChannelModelEndpoint{}) ||
		db.Migrator().HasTable(&GroupModel{}) || db.Migrator().HasTable(&GroupModelChannel{}) {
		t.Fatal("catalog migration must not create or change channel or group configuration")
	}
}
