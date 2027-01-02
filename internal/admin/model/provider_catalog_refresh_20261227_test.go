package model

import (
	"slices"
	"testing"
)

func TestProviderCatalogRefresh20261227ModelsAndPricing(t *testing.T) {
	details := providerMigrationDetailsByProvider(t)

	baiduExpected := []struct {
		model        string
		input        float64
		output       float64
		cache        float64
		reasoning    bool
		componentLen int
	}{
		{"ernie-5.5-flash-preview", 2, 8, 0.2, true, 5},
		{"ernie-light-dt-1.0", 8, 28, 0.8, true, 1},
		{"ernie-5.1", 4, 18, 0, false, 2},
	}
	for _, want := range baiduExpected {
		got, ok := details["baidu"][want.model]
		if !ok {
			t.Fatalf("baidu/%s missing from merged catalog", want.model)
		}
		if got.Status != ProviderModelStatusActive || got.IsDeleted || got.Type != ProviderModelTypeText {
			t.Fatalf("baidu/%s lifecycle/type = %q/%t/%q", want.model, got.Status, got.IsDeleted, got.Type)
		}
		if !slices.Equal(got.SupportedEndpoints, []string{ChannelModelEndpointChat}) {
			t.Fatalf("baidu/%s endpoints = %#v", want.model, got.SupportedEndpoints)
		}
		if got.InputPrice != want.input || got.OutputPrice != want.output ||
			got.PriceUnit != ProviderPriceUnitPer1MTokens || got.Currency != ProviderPriceCurrencyCNY {
			t.Fatalf("baidu/%s pricing = %#v", want.model, got)
		}
		if got.Source != "migration" || got.SourceURL != "https://cloud.baidu.com/doc/qianfan/s/wmh4sv6ya" {
			t.Fatalf("baidu/%s source = %q/%q", want.model, got.Source, got.SourceURL)
		}
		if ProviderModelTagsContain(got.Tags, ProviderModelTagReasoning) != want.reasoning {
			t.Fatalf("baidu/%s reasoning tag = %#v", want.model, got.Tags)
		}
		if len(got.PriceComponents) != want.componentLen {
			t.Fatalf("baidu/%s price components = %#v", want.model, got.PriceComponents)
		}
		if got.Specification == nil || !slices.Equal(got.Specification.Endpoints[ChannelModelEndpointChat].InputModalities, []string{"text"}) ||
			!slices.Equal(got.Specification.Endpoints[ChannelModelEndpointChat].OutputModalities, []string{"text"}) {
			t.Fatalf("baidu/%s specification = %#v", want.model, got.Specification)
		}
		if want.cache > 0 {
			found := false
			for _, cache := range got.PriceComponents {
				if cache.Component != ProviderModelPriceComponentTextCacheRead || cache.Condition != "" || cache.InputPrice != want.cache ||
					cache.PriceUnit != ProviderPriceUnitPer1MTokens || cache.Currency != ProviderPriceCurrencyCNY {
					continue
				}
				found = true
				break
			}
			if !found {
				t.Fatalf("baidu/%s missing default cache component: %#v", want.model, got.PriceComponents)
			}
		}
	}

	ernie51 := details["baidu"]["ernie-5.1"]
	wantTiers := map[string][2]float64{
		"prompt_tokens_lte=32000":                         {4, 18},
		"prompt_tokens_gt=32000;prompt_tokens_lte=128000": {6, 22},
	}
	for _, component := range ernie51.PriceComponents {
		want, ok := wantTiers[component.Condition]
		if !ok {
			t.Fatalf("baidu/ernie-5.1 unexpected component %#v", component)
		}
		if component.Component != ProviderModelPriceComponentText || component.InputPrice != want[0] || component.OutputPrice != want[1] ||
			component.PriceUnit != ProviderPriceUnitPer1MTokens || component.Currency != ProviderPriceCurrencyCNY {
			t.Fatalf("baidu/ernie-5.1 component %q = %#v", component.Condition, component)
		}
		delete(wantTiers, component.Condition)
	}
	if len(wantTiers) != 0 {
		t.Fatalf("baidu/ernie-5.1 missing tiers: %#v", wantTiers)
	}
	basePricing := ResolvedModelPricing{
		Model: ernie51.Model, Provider: "baidu", Type: ernie51.Type,
		InputPrice: ernie51.InputPrice, OutputPrice: ernie51.OutputPrice,
		PriceUnit: ernie51.PriceUnit, Currency: ernie51.Currency,
		PriceComponents: ernie51.PriceComponents,
	}
	low := ResolveTextUsagePricing(basePricing, ChannelModelEndpointChat, 32000, 1)
	high := ResolveTextUsagePricing(basePricing, ChannelModelEndpointChat, 32001, 1)
	if low.InputPrice != 4 || low.OutputPrice != 18 || low.MatchedCondition != "prompt_tokens_lte=32000" {
		t.Fatalf("baidu/ernie-5.1 low tier pricing = %#v", low)
	}
	if high.InputPrice != 6 || high.OutputPrice != 22 || high.MatchedCondition != "prompt_tokens_gt=32000;prompt_tokens_lte=128000" {
		t.Fatalf("baidu/ernie-5.1 high tier pricing = %#v", high)
	}

	volcengineExpected := []struct {
		model      string
		input      float64
		output     float64
		cache      float64
		modalities []string
	}{
		{"doubao-seed-evolving", 3, 15, 0.15, []string{"audio", "image", "text", "video"}},
		{"doubao-seed-2-2-turbo-261215", 3, 15, 0.15, []string{"audio", "image", "text"}},
		{"doubao-seed-2-1-pro-260915", 6, 30, 1.2, []string{"image", "text"}},
		{"doubao-seed-2-1-lite-260915", 0.8, 2.7, 0.16, []string{"audio", "image", "text"}},
		{"doubao-seed-2-1-turbo-260628", 3, 15, 0.6, []string{"image", "text"}},
	}
	for _, want := range volcengineExpected {
		got, ok := details["volcengine"][want.model]
		if !ok {
			t.Fatalf("volcengine/%s missing from merged catalog", want.model)
		}
		if got.Status != ProviderModelStatusActive || got.IsDeleted || got.Type != ProviderModelTypeText {
			t.Fatalf("volcengine/%s lifecycle/type = %q/%t/%q", want.model, got.Status, got.IsDeleted, got.Type)
		}
		if !slices.Equal(got.SupportedEndpoints, []string{ChannelModelEndpointChat, ChannelModelEndpointResponses}) {
			t.Fatalf("volcengine/%s endpoints = %#v", want.model, got.SupportedEndpoints)
		}
		for _, tag := range []string{ProviderModelTagText, ProviderModelTagReasoning, ProviderModelTagToolCalling, ProviderModelTagVision, ProviderModelTagStructuredOutput} {
			if !ProviderModelTagsContain(got.Tags, tag) {
				t.Fatalf("volcengine/%s tags = %#v, missing %q", want.model, got.Tags, tag)
			}
		}
		if got.InputPrice != want.input || got.OutputPrice != want.output ||
			got.PriceUnit != ProviderPriceUnitPer1MTokens || got.Currency != ProviderPriceCurrencyCNY {
			t.Fatalf("volcengine/%s pricing = %#v", want.model, got)
		}
		if len(got.PriceComponents) != 1 {
			t.Fatalf("volcengine/%s price components = %#v", want.model, got.PriceComponents)
		}
		cache := got.PriceComponents[0]
		if cache.Component != ProviderModelPriceComponentTextCacheRead || cache.Condition != "" || cache.InputPrice != want.cache ||
			cache.PriceUnit != ProviderPriceUnitPer1MTokens || cache.Currency != ProviderPriceCurrencyCNY {
			t.Fatalf("volcengine/%s cache component = %#v", want.model, cache)
		}
		if got.Specification == nil {
			t.Fatalf("volcengine/%s specification is nil", want.model)
		}
		for _, endpoint := range []string{ChannelModelEndpointChat, ChannelModelEndpointResponses} {
			spec, ok := got.Specification.Endpoints[endpoint]
			if !ok || !slices.Equal(spec.InputModalities, want.modalities) || !slices.Equal(spec.OutputModalities, []string{"text"}) {
				t.Fatalf("volcengine/%s %s specification = %#v", want.model, endpoint, spec)
			}
		}
	}

	if _, ok := details["volcengine"]["doubao-seed-2-0-lite-260428"]; !ok {
		t.Fatal("incremental refresh must not remove existing volcengine models")
	}
	if _, ok := details["baidu"]["ernie-4.5-turbo-128k"]; !ok {
		t.Fatal("incremental refresh must not remove existing baidu models")
	}
}

func TestProviderCatalogRefresh20261227MigrationIsIdempotent(t *testing.T) {
	versions, err := configuredMigrationVersions(mainVersionedMigrations())
	if err != nil {
		t.Fatalf("main migration versions invalid: %v", err)
	}
	count := 0
	for _, version := range versions {
		if version == "202612271200_refresh_baidu_volcengine_catalog" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("Baidu and Volcengine catalog refresh migration registered %d times, want 1", count)
	}

	db := newProviderMigrationTestDB(t)
	if err := db.AutoMigrate(&ProviderModel{}, &ProviderModelPriceComponent{}); err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&ProviderModel{
		Provider: "openai", Model: "unrelated-model", Tags: ProviderModelTypeText,
		Status: ProviderModelStatusActive, Source: "manual", InputPrice: 42,
		PriceUnit: ProviderPriceUnitPer1MTokens, Currency: ProviderPriceCurrencyUSD,
	}).Error; err != nil {
		t.Fatal(err)
	}
	var migration *versionedMigration
	for _, candidate := range mainVersionedMigrations() {
		if candidate.Version == "202612271200_refresh_baidu_volcengine_catalog" {
			current := candidate
			migration = &current
			break
		}
	}
	if migration == nil {
		t.Fatal("Baidu and Volcengine catalog refresh migration is not registered")
	}
	for range 2 {
		if err := runVersionedMigrations(db, migrationScopeMain, []versionedMigration{*migration}); err != nil {
			t.Fatalf("apply catalog refresh: %v", err)
		}
	}
	if err := migration.Up(db); err != nil {
		t.Fatalf("reapply catalog refresh: %v", err)
	}

	for _, testCase := range []struct {
		provider, model string
		input, output   float64
	}{
		{"baidu", "ernie-5.5-flash-preview", 2, 8},
		{"baidu", "ernie-light-dt-1.0", 8, 28},
		{"baidu", "ernie-5.1", 4, 18},
		{"volcengine", "doubao-seed-evolving", 3, 15},
		{"volcengine", "doubao-seed-2-2-turbo-261215", 3, 15},
		{"volcengine", "doubao-seed-2-1-pro-260915", 6, 30},
		{"volcengine", "doubao-seed-2-1-lite-260915", 0.8, 2.7},
		{"volcengine", "doubao-seed-2-1-turbo-260628", 3, 15},
	} {
		var row ProviderModel
		if err := db.First(&row, "provider = ? AND model = ?", testCase.provider, testCase.model).Error; err != nil {
			t.Fatalf("load %s/%s: %v", testCase.provider, testCase.model, err)
		}
		if row.InputPrice != testCase.input || row.OutputPrice != testCase.output ||
			row.PriceUnit != ProviderPriceUnitPer1MTokens || row.Currency != ProviderPriceCurrencyCNY || row.Status != ProviderModelStatusActive || row.IsDeleted {
			t.Fatalf("%s/%s stored entry = %#v", testCase.provider, testCase.model, row)
		}
	}
	var modelCount, componentCount int64
	if err := db.Model(&ProviderModel{}).Where("provider IN ?", []string{"baidu", "volcengine"}).Count(&modelCount).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&ProviderModelPriceComponent{}).Where("provider IN ?", []string{"baidu", "volcengine"}).Count(&componentCount).Error; err != nil {
		t.Fatal(err)
	}
	if modelCount != 36 || componentCount == 0 {
		t.Fatalf("stored catalog rows = %d model(s), %d price component(s)", modelCount, componentCount)
	}
	var unrelated ProviderModel
	if err := db.First(&unrelated, "provider = ? AND model = ?", "openai", "unrelated-model").Error; err != nil {
		t.Fatal(err)
	}
	if unrelated.InputPrice != 42 || unrelated.Source != "manual" {
		t.Fatalf("refresh changed another provider: %#v", unrelated)
	}
	if db.Migrator().HasTable(&ChannelModel{}) || db.Migrator().HasTable(&ChannelModelEndpoint{}) ||
		db.Migrator().HasTable(&GroupModel{}) || db.Migrator().HasTable(&GroupModelChannel{}) {
		t.Fatal("catalog migration must not create or change channel or group configuration")
	}
}
