package model

import (
	"slices"
	"testing"
)

func TestProviderCatalogRefresh20261223ModelsAndPricing(t *testing.T) {
	details := providerMigrationDetailsByProvider(t)

	glm := details["zhipu"]["glm-5.4"]
	if glm.Status != ProviderModelStatusActive || glm.IsDeleted || glm.Type != ProviderModelTypeText {
		t.Fatalf("GLM-5.4 lifecycle/type = %#v", glm)
	}
	if !slices.Equal(glm.SupportedEndpoints, []string{ChannelModelEndpointChat, ChannelModelEndpointResponses, ChannelModelEndpointMessages}) {
		t.Fatalf("GLM-5.4 endpoints = %#v", glm.SupportedEndpoints)
	}
	if glm.InputPrice != 8 || glm.OutputPrice != 28 ||
		glm.PriceUnit != ProviderPriceUnitPer1MTokens || glm.Currency != ProviderPriceCurrencyCNY {
		t.Fatalf("GLM-5.4 pricing = %#v", glm)
	}
	if !ProviderModelTagsContain(glm.Tags, ProviderModelTagVision) ||
		!ProviderModelTagsContain(glm.Tags, ProviderModelTagReasoning) ||
		!ProviderModelTagsContain(glm.Tags, ProviderModelTagToolCalling) {
		t.Fatalf("GLM-5.4 tags = %#v", glm.Tags)
	}
	if glm.Specification == nil {
		t.Fatalf("GLM-5.4 specification = %#v", glm.Specification)
	}
	for _, endpoint := range glm.SupportedEndpoints {
		if !slices.Equal(glm.Specification.Endpoints[endpoint].InputModalities, []string{"file", "image", "text", "video"}) ||
			!slices.Equal(glm.Specification.Endpoints[endpoint].OutputModalities, []string{"text"}) {
			t.Errorf("GLM-5.4 %s specification = %#v", endpoint, glm.Specification.Endpoints[endpoint])
		}
	}

	for _, testCase := range []struct {
		model                string
		input, output, cache float64
		vision               bool
		status               string
	}{
		{"deepseek-flash", 0.3, 1.2, 0.006, true, ProviderModelStatusActive},
		{"deepseek-v4-pro", 1.32, 3.96, 0.044, false, ProviderModelStatusActive},
		{"deepseek-v4-flash", 0.3, 1.2, 0.006, true, ProviderModelStatusDeprecated},
		{"deepseek-v4-flash-vision-exp", 0.3, 1.2, 0.006, true, ProviderModelStatusDeprecated},
	} {
		got := details["deepseek"][testCase.model]
		if got.Status != testCase.status || got.IsDeleted {
			t.Errorf("%s lifecycle = %q deleted=%t", testCase.model, got.Status, got.IsDeleted)
		}
		if got.Type != ProviderModelTypeText ||
			(testCase.status == ProviderModelStatusActive &&
				!slices.Equal(got.SupportedEndpoints, []string{ChannelModelEndpointChat, ChannelModelEndpointResponses, ChannelModelEndpointMessages})) {
			t.Errorf("%s type/endpoints = %q/%#v", testCase.model, got.Type, got.SupportedEndpoints)
		}
		if got.InputPrice != testCase.input || got.OutputPrice != testCase.output ||
			got.PriceUnit != ProviderPriceUnitPer1MTokens || got.Currency != ProviderPriceCurrencyUSD {
			t.Errorf("%s pricing = %#v", testCase.model, got)
		}
		if hasVision := ProviderModelTagsContain(got.Tags, ProviderModelTagVision); hasVision != testCase.vision {
			t.Errorf("%s vision tag = %#v", testCase.model, got.Tags)
		}
		if len(got.PriceComponents) != 1 ||
			got.PriceComponents[0].Component != ProviderModelPriceComponentTextCacheRead ||
			got.PriceComponents[0].InputPrice != testCase.cache ||
			got.PriceComponents[0].PriceUnit != ProviderPriceUnitPer1MTokens {
			t.Errorf("%s cache pricing = %#v", testCase.model, got.PriceComponents)
		}
		if testCase.model == "deepseek-flash" && got.Description != "DeepSeek-V4.1-Flash-1214，支持文本和图片输入、思考模式及工具调用。" {
			t.Errorf("DeepSeek Flash description = %q", got.Description)
		}
		if testCase.model == "deepseek-v4-pro" && got.Description != "DeepSeek-V4-Pro-0813，支持文本输入、思考模式及工具调用。" {
			t.Errorf("DeepSeek Pro description = %q", got.Description)
		}
	}

	for modelName, want := range map[string]struct {
		input, output, cache float64
	}{
		"glm-5.3":        {0.008, 0.028, 0.002},
		"glm-5.3-flash":  {0.0008, 0.0028, 0.00023},
		"glm-5.3-flashx": {0.002, 0.007, 0.00057},
	} {
		got := details["zhipu"][modelName]
		if got.InputPrice != want.input || got.OutputPrice != want.output ||
			got.PriceUnit != ProviderPriceUnitPer1KTokens || got.Currency != ProviderPriceCurrencyCNY {
			t.Errorf("%s pricing = %#v", modelName, got)
		}
		if len(got.PriceComponents) == 0 ||
			got.PriceComponents[0].Component != ProviderModelPriceComponentTextCacheRead ||
			got.PriceComponents[0].InputPrice != want.cache ||
			got.PriceComponents[0].PriceUnit != ProviderPriceUnitPer1KTokens {
			t.Errorf("%s cache pricing = %#v", modelName, got.PriceComponents)
		}
	}
}

func TestProviderCatalogRefresh20261223MigrationIsIdempotent(t *testing.T) {
	db := newProviderMigrationTestDB(t)
	var migration *versionedMigration
	for _, candidate := range mainVersionedMigrations() {
		if candidate.Version == "202612231200_refresh_zhipu_deepseek_catalog" {
			current := candidate
			migration = &current
			break
		}
	}
	if migration == nil {
		t.Fatal("Zhipu and DeepSeek catalog refresh migration is not registered")
	}

	for range 2 {
		if err := migration.Up(db); err != nil {
			t.Fatalf("apply catalog refresh: %v", err)
		}
	}

	for _, testCase := range []struct {
		provider, model string
		input, output   float64
		unit, currency  string
	}{
		{"zhipu", "glm-5.4", 8, 28, ProviderPriceUnitPer1MTokens, ProviderPriceCurrencyCNY},
		{"deepseek", "deepseek-flash", 0.3, 1.2, ProviderPriceUnitPer1MTokens, ProviderPriceCurrencyUSD},
		{"deepseek", "deepseek-v4-pro", 1.32, 3.96, ProviderPriceUnitPer1MTokens, ProviderPriceCurrencyUSD},
	} {
		var row ProviderModel
		if err := db.First(&row, "provider = ? AND model = ?", testCase.provider, testCase.model).Error; err != nil {
			t.Fatalf("load %s/%s: %v", testCase.provider, testCase.model, err)
		}
		if row.InputPrice != testCase.input || row.OutputPrice != testCase.output ||
			row.PriceUnit != testCase.unit || row.Currency != testCase.currency {
			t.Errorf("%s/%s stored pricing = %#v", testCase.provider, testCase.model, row)
		}
	}

	var cache ProviderModelPriceComponent
	if err := db.First(&cache, "provider = ? AND model = ? AND component = ? AND condition = ?",
		"zhipu", "glm-5.4", ProviderModelPriceComponentTextCacheRead, "mode=standard").Error; err != nil {
		t.Fatalf("load GLM-5.4 cache price: %v", err)
	}
	if cache.InputPrice != 2 || cache.PriceUnit != ProviderPriceUnitPer1MTokens {
		t.Fatalf("GLM-5.4 cache pricing = %#v", cache)
	}
}
