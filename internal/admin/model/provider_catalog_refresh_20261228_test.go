package model

import (
	"slices"
	"testing"
)

func TestProviderCatalogRefresh20261228OpenAIGPT6Pricing(t *testing.T) {
	details := providerMigrationDetailsByProvider(t)["openai"]
	tests := []struct {
		model           string
		input           float64
		output          float64
		longInput       float64
		longOutput      float64
		cacheReadShort  float64
		cacheWriteShort float64
		cacheReadLong   float64
		cacheWriteLong  float64
		sourceURL       string
	}{
		{
			model:           "gpt-6.2-sol",
			input:           0.002,
			output:          0.01,
			longInput:       0.004,
			longOutput:      0.015,
			cacheReadShort:  0.0001,
			cacheWriteShort: 0.0025,
			cacheReadLong:   0.0002,
			cacheWriteLong:  0.005,
			sourceURL:       "https://developers.openai.com/api/docs/models/gpt-6.2-sol",
		},
		{
			model:           "gpt-6.1-terra",
			input:           0.001,
			output:          0.005,
			longInput:       0.002,
			longOutput:      0.0075,
			cacheReadShort:  0.00005,
			cacheWriteShort: 0.00125,
			cacheReadLong:   0.0001,
			cacheWriteLong:  0.0025,
			sourceURL:       "https://developers.openai.com/api/docs/models/gpt-6.1-terra",
		},
		{
			model:           "gpt-6-luna",
			input:           0.0001,
			output:          0.0005,
			longInput:       0.0002,
			longOutput:      0.00075,
			cacheReadShort:  0.00001,
			cacheWriteShort: 0.000125,
			cacheReadLong:   0.00002,
			cacheWriteLong:  0.00025,
			sourceURL:       "https://developers.openai.com/api/docs/models/gpt-6-luna",
		},
	}

	for _, tt := range tests {
		got, ok := details[tt.model]
		if !ok {
			t.Fatalf("openai/%s missing from merged catalog", tt.model)
		}
		if got.Status != ProviderModelStatusActive || got.IsDeleted || got.Type != ProviderModelTypeText {
			t.Fatalf("openai/%s lifecycle/type = %q/%t/%q", tt.model, got.Status, got.IsDeleted, got.Type)
		}
		for _, tag := range []string{
			ProviderModelTagText,
			ProviderModelTagReasoning,
			ProviderModelTagToolCalling,
			ProviderModelTagVision,
			ProviderModelTagStructuredOutput,
		} {
			if !ProviderModelTagsContain(got.Tags, tag) {
				t.Fatalf("openai/%s missing tag %q in %#v", tt.model, tag, got.Tags)
			}
		}
		if !slices.Equal(got.SupportedEndpoints, []string{ChannelModelEndpointChat, ChannelModelEndpointResponses}) {
			t.Fatalf("openai/%s endpoints = %#v", tt.model, got.SupportedEndpoints)
		}
		if got.Specification == nil {
			t.Fatalf("openai/%s specification missing", tt.model)
		}
		for _, endpoint := range []string{ChannelModelEndpointChat, ChannelModelEndpointResponses} {
			specification, ok := got.Specification.Endpoints[endpoint]
			if !ok {
				t.Fatalf("openai/%s missing %s specification", tt.model, endpoint)
			}
			if !slices.Equal(specification.InputModalities, []string{"image", "text"}) ||
				!slices.Equal(specification.OutputModalities, []string{"text"}) {
				t.Fatalf("openai/%s %s modalities = %#v", tt.model, endpoint, specification)
			}
		}
		if got.InputPrice != tt.input || got.OutputPrice != tt.output ||
			got.PriceUnit != ProviderPriceUnitPer1KTokens || got.Currency != ProviderPriceCurrencyUSD {
			t.Fatalf("openai/%s base pricing = %#v", tt.model, got)
		}
		if got.Source != "migration" || got.SourceURL != tt.sourceURL {
			t.Fatalf("openai/%s source = %q/%q", tt.model, got.Source, got.SourceURL)
		}
		if len(got.PriceComponents) != 5 {
			t.Fatalf("openai/%s price component count = %d, want 5", tt.model, len(got.PriceComponents))
		}

		seen := make(map[string]bool)
		for _, component := range got.PriceComponents {
			seen[component.Component+"|"+component.Condition] = true
			if component.PriceUnit != ProviderPriceUnitPer1KTokens || component.Currency != ProviderPriceCurrencyUSD ||
				component.Source != "migration" || component.SourceURL != "https://developers.openai.com/api/docs/pricing" {
				t.Fatalf("openai/%s component metadata = %#v", tt.model, component)
			}
		}
		for _, key := range []string{
			ProviderModelPriceComponentTextCacheRead + "|prompt_tokens_lte=272000",
			ProviderModelPriceComponentTextCacheWrite + "|prompt_tokens_lte=272000",
			ProviderModelPriceComponentText + "|prompt_tokens_gt=272000",
			ProviderModelPriceComponentTextCacheRead + "|prompt_tokens_gt=272000",
			ProviderModelPriceComponentTextCacheWrite + "|prompt_tokens_gt=272000",
		} {
			if !seen[key] {
				t.Fatalf("openai/%s missing price component %q", tt.model, key)
			}
		}

		pricing := ResolvedModelPricing{
			Model: got.Model, Provider: "openai", Type: got.Type,
			InputPrice: got.InputPrice, OutputPrice: got.OutputPrice,
			PriceUnit: got.PriceUnit, Currency: got.Currency,
			PriceComponents: got.PriceComponents,
		}
		shortContext := ResolveTextUsagePricing(pricing, ChannelModelEndpointResponses, 272000, 100)
		if shortContext.InputPrice != tt.input || shortContext.OutputPrice != tt.output {
			t.Fatalf("openai/%s short-context prices = %v/%v", tt.model, shortContext.InputPrice, shortContext.OutputPrice)
		}
		longContext := ResolveTextUsagePricing(pricing, ChannelModelEndpointResponses, 272001, 100)
		if longContext.InputPrice != tt.longInput || longContext.OutputPrice != tt.longOutput {
			t.Fatalf("openai/%s long-context prices = %v/%v", tt.model, longContext.InputPrice, longContext.OutputPrice)
		}
		for _, check := range []struct {
			component string
			prompt    string
			want      float64
		}{
			{ProviderModelPriceComponentTextCacheRead, "272000", tt.cacheReadShort},
			{ProviderModelPriceComponentTextCacheWrite, "272000", tt.cacheWriteShort},
			{ProviderModelPriceComponentTextCacheRead, "272001", tt.cacheReadLong},
			{ProviderModelPriceComponentTextCacheWrite, "272001", tt.cacheWriteLong},
		} {
			component, ok := SelectProviderPriceComponent(got.PriceComponents, check.component, map[string]string{
				"mode": "standard", "prompt_tokens": check.prompt,
			})
			if !ok || component.InputPrice != check.want {
				t.Fatalf("openai/%s %s at %s tokens = %#v, want %v", tt.model, check.component, check.prompt, component, check.want)
			}
		}
	}
}

func TestProviderCatalogRefresh20261228MigrationIsIdempotent(t *testing.T) {
	versions, err := configuredMigrationVersions(mainVersionedMigrations())
	if err != nil {
		t.Fatalf("main migration versions invalid: %v", err)
	}
	count := 0
	for _, version := range versions {
		if version == "202612281510_refresh_openai_gpt6_pricing" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("OpenAI GPT-6 pricing migration registered %d times, want 1", count)
	}

	db := newProviderMigrationTestDB(t)
	if err := db.AutoMigrate(&ProviderModel{}, &ProviderModelPriceComponent{}); err != nil {
		t.Fatal(err)
	}
	for _, row := range []ProviderModel{
		{
			Provider: "openai", Model: "manual-unrelated-model", Tags: ProviderModelTypeText,
			Status: ProviderModelStatusActive, Source: "manual", InputPrice: 42,
			PriceUnit: ProviderPriceUnitPer1MTokens, Currency: ProviderPriceCurrencyUSD,
		},
		{
			Provider: "anthropic", Model: "manual-other-provider", Tags: ProviderModelTypeText,
			Status: ProviderModelStatusActive, Source: "manual", InputPrice: 21,
			PriceUnit: ProviderPriceUnitPer1MTokens, Currency: ProviderPriceCurrencyUSD,
		},
	} {
		if err := db.Create(&row).Error; err != nil {
			t.Fatal(err)
		}
	}

	var migration *versionedMigration
	for _, candidate := range mainVersionedMigrations() {
		if candidate.Version == "202612281510_refresh_openai_gpt6_pricing" {
			current := candidate
			migration = &current
			break
		}
	}
	if migration == nil {
		t.Fatal("OpenAI GPT-6 pricing migration is not registered")
	}
	for range 2 {
		if err := runVersionedMigrations(db, migrationScopeMain, []versionedMigration{*migration}); err != nil {
			t.Fatalf("apply GPT-6 pricing migration: %v", err)
		}
	}
	if err := migration.Up(db); err != nil {
		t.Fatalf("reapply GPT-6 pricing migration: %v", err)
	}

	for _, modelName := range []string{"gpt-6.2-sol", "gpt-6.1-terra", "gpt-6-luna"} {
		var modelCount, componentCount int64
		if err := db.Model(&ProviderModel{}).Where("provider = ? AND model = ?", "openai", modelName).Count(&modelCount).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Model(&ProviderModelPriceComponent{}).Where("provider = ? AND model = ?", "openai", modelName).Count(&componentCount).Error; err != nil {
			t.Fatal(err)
		}
		if modelCount != 1 || componentCount != 5 {
			t.Fatalf("openai/%s rows = %d model(s), %d component(s), want 1 and 5", modelName, modelCount, componentCount)
		}
	}

	var manualHeadline ProviderModel
	if err := db.First(&manualHeadline, "provider = ? AND model = ?", "openai", "manual-unrelated-model").Error; err != nil {
		t.Fatal(err)
	}
	if manualHeadline.InputPrice != 42 || manualHeadline.Source != "manual" {
		t.Fatalf("OpenAI refresh changed manual row: %#v", manualHeadline)
	}
	var manualOther ProviderModel
	if err := db.First(&manualOther, "provider = ? AND model = ?", "anthropic", "manual-other-provider").Error; err != nil {
		t.Fatal(err)
	}
	if manualOther.InputPrice != 21 || manualOther.Source != "manual" {
		t.Fatalf("OpenAI-only refresh changed another provider: %#v", manualOther)
	}
	var untouchedCount int64
	if err := db.Model(&ProviderModel{}).Where("provider IN ?", []string{"amazon-nova", "assemblyai"}).Count(&untouchedCount).Error; err != nil {
		t.Fatal(err)
	}
	if untouchedCount != 0 {
		t.Fatalf("OpenAI-only refresh created %d row(s) for unchanged providers", untouchedCount)
	}
	if db.Migrator().HasTable(&ChannelModel{}) || db.Migrator().HasTable(&ChannelModelEndpoint{}) ||
		db.Migrator().HasTable(&GroupModel{}) || db.Migrator().HasTable(&GroupModelChannel{}) {
		t.Fatal("catalog migration must not create or change channel or group configuration")
	}
}
