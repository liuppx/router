package model

import (
	"slices"
	"strings"
	"testing"
)

func TestProviderCatalogRefresh20261231ModelsAndPricing(t *testing.T) {
	details := providerMigrationDetailsByProvider(t)

	cohereExpected := []struct {
		model  string
		input  float64
		output float64
		source string
	}{
		{"command-r-08-2024", 0.15, 0.6, "https://docs.cohere.com/docs/command-r"},
		{"command-r-plus-08-2024", 2.5, 10, "https://docs.cohere.com/docs/command-r-plus"},
	}
	for _, want := range cohereExpected {
		got, ok := details["cohere"][want.model]
		if !ok {
			t.Fatalf("cohere/%s missing from merged catalog", want.model)
		}
		if got.Status != ProviderModelStatusActive || got.IsDeleted || got.Type != ProviderModelTypeText {
			t.Fatalf("cohere/%s lifecycle/type = %q/%t/%q", want.model, got.Status, got.IsDeleted, got.Type)
		}
		if !slices.Equal(got.SupportedEndpoints, []string{ChannelModelEndpointChat}) {
			t.Fatalf("cohere/%s endpoints = %#v", want.model, got.SupportedEndpoints)
		}
		if got.InputPrice != want.input || got.OutputPrice != want.output ||
			got.PriceUnit != ProviderPriceUnitPer1MTokens || got.Currency != ProviderPriceCurrencyUSD {
			t.Fatalf("cohere/%s pricing = %#v", want.model, got)
		}
		if got.Source != "migration" || got.SourceURL != want.source {
			t.Fatalf("cohere/%s source = %q/%q", want.model, got.Source, got.SourceURL)
		}
		for _, tag := range []string{ProviderModelTagText, ProviderModelTagToolCalling, ProviderModelTagReasoning, ProviderModelTagStructuredOutput} {
			if !ProviderModelTagsContain(got.Tags, tag) {
				t.Fatalf("cohere/%s tags = %#v, missing %q", want.model, got.Tags, tag)
			}
		}
		if got.Specification == nil || !slices.Equal(got.Specification.Endpoints[ChannelModelEndpointChat].InputModalities, []string{"text"}) ||
			!slices.Equal(got.Specification.Endpoints[ChannelModelEndpointChat].OutputModalities, []string{"text"}) {
			t.Fatalf("cohere/%s specification = %#v", want.model, got.Specification)
		}
	}
	if got := details["cohere"]["command-a-03-2025"]; got.InputPrice != 0.0025 || got.OutputPrice != 0.01 ||
		got.PriceUnit != ProviderPriceUnitPer1KTokens || got.Currency != ProviderPriceCurrencyUSD {
		t.Fatalf("cohere/command-a-03-2025 regressed = %#v", got)
	}

	character, ok := details["volcengine"]["doubao-seed-character-260628"]
	if !ok {
		t.Fatal("volcengine/doubao-seed-character-260628 missing from merged catalog")
	}
	if character.Status != ProviderModelStatusActive || character.IsDeleted || character.Type != ProviderModelTypeText {
		t.Fatalf("volcengine/doubao-seed-character-260628 lifecycle/type = %q/%t/%q", character.Status, character.IsDeleted, character.Type)
	}
	if !slices.Equal(character.SupportedEndpoints, []string{ChannelModelEndpointChat, ChannelModelEndpointResponses}) {
		t.Fatalf("volcengine/doubao-seed-character-260628 endpoints = %#v", character.SupportedEndpoints)
	}
	if character.InputPrice != 0.8 || character.OutputPrice != 2 || character.PriceUnit != ProviderPriceUnitPer1MTokens || character.Currency != ProviderPriceCurrencyCNY {
		t.Fatalf("volcengine/doubao-seed-character-260628 pricing = %#v", character)
	}
	if character.SourceURL != "https://docs.volcengine.com/docs/ark/model-pricing?lang=zh" {
		t.Fatalf("volcengine/doubao-seed-character-260628 source = %q", character.SourceURL)
	}
	for _, tag := range []string{ProviderModelTagText, ProviderModelTagReasoning, ProviderModelTagVision, ProviderModelTagToolCalling, ProviderModelTagStructuredOutput} {
		if !ProviderModelTagsContain(character.Tags, tag) {
			t.Fatalf("volcengine/doubao-seed-character-260628 tags = %#v, missing %q", character.Tags, tag)
		}
	}
	wantCharacterTiers := map[string][2]float64{
		"prompt_tokens_lte=32000":                         {0.8, 2},
		"prompt_tokens_gt=32000;prompt_tokens_lte=128000": {1.2, 6},
	}
	for _, component := range character.PriceComponents {
		if component.Component == ProviderModelPriceComponentTextCacheRead {
			if component.InputPrice != 0.16 || component.PriceUnit != ProviderPriceUnitPer1MTokens || component.Currency != ProviderPriceCurrencyCNY {
				t.Fatalf("volcengine/doubao-seed-character-260628 cache component = %#v", component)
			}
			continue
		}
		want, ok := wantCharacterTiers[component.Condition]
		if !ok {
			t.Fatalf("volcengine/doubao-seed-character-260628 unexpected component = %#v", component)
		}
		if component.Component != ProviderModelPriceComponentText || component.InputPrice != want[0] || component.OutputPrice != want[1] ||
			component.PriceUnit != ProviderPriceUnitPer1MTokens || component.Currency != ProviderPriceCurrencyCNY {
			t.Fatalf("volcengine/doubao-seed-character-260628 component %q = %#v", component.Condition, component)
		}
		delete(wantCharacterTiers, component.Condition)
	}
	if len(wantCharacterTiers) != 0 {
		t.Fatalf("volcengine/doubao-seed-character-260628 missing tiers: %#v", wantCharacterTiers)
	}
	characterBase := ResolvedModelPricing{
		Model: character.Model, Provider: "volcengine", Type: character.Type,
		InputPrice: character.InputPrice, OutputPrice: character.OutputPrice,
		PriceUnit: character.PriceUnit, Currency: character.Currency,
		PriceComponents: character.PriceComponents,
	}
	low := ResolveTextUsagePricing(characterBase, ChannelModelEndpointChat, 32000, 1)
	high := ResolveTextUsagePricing(characterBase, ChannelModelEndpointChat, 32001, 1)
	if low.InputPrice != 0.8 || low.OutputPrice != 2 || low.MatchedCondition != "prompt_tokens_lte=32000" {
		t.Fatalf("volcengine/doubao-seed-character-260628 low tier pricing = %#v", low)
	}
	if high.InputPrice != 1.2 || high.OutputPrice != 6 || high.MatchedCondition != "prompt_tokens_gt=32000;prompt_tokens_lte=128000" {
		t.Fatalf("volcengine/doubao-seed-character-260628 high tier pricing = %#v", high)
	}
	for _, endpoint := range []string{ChannelModelEndpointChat, ChannelModelEndpointResponses} {
		spec, ok := character.Specification.Endpoints[endpoint]
		if !ok || !slices.Equal(spec.InputModalities, []string{"image", "text"}) || !slices.Equal(spec.OutputModalities, []string{"text"}) {
			t.Fatalf("volcengine/doubao-seed-character-260628 %s specification = %#v", endpoint, spec)
		}
	}

	seedance26, ok := details["volcengine"]["doubao-seedance-2-6-261215"]
	if !ok {
		t.Fatal("volcengine/doubao-seedance-2-6-261215 missing from merged catalog")
	}
	if seedance26.Status != ProviderModelStatusActive || seedance26.IsDeleted || seedance26.Type != ProviderModelTypeVideo {
		t.Fatalf("volcengine/doubao-seedance-2-6-261215 lifecycle/type = %q/%t/%q", seedance26.Status, seedance26.IsDeleted, seedance26.Type)
	}
	if len(seedance26.SupportedEndpoints) != 0 {
		t.Fatalf("volcengine/doubao-seedance-2-6-261215 endpoints = %#v, want empty until video task protocol is supported", seedance26.SupportedEndpoints)
	}
	if seedance26.OutputPrice != 0.07 || seedance26.PriceUnit != ProviderPriceUnitPer1KTokens || seedance26.Currency != ProviderPriceCurrencyCNY {
		t.Fatalf("volcengine/doubao-seedance-2-6-261215 default pricing = %#v", seedance26)
	}
	assertVolcengineVideoTierPricing(t, seedance26, map[string]float64{
		"720p|false":  0.07,
		"720p|true":   0.042,
		"1080p|false": 0.077,
		"1080p|true":  0.046,
		"4k|false":    0.031,
		"4k|true":     0.019,
	})

	seedance20, ok := details["volcengine"]["doubao-seedance-2-0-260128"]
	if !ok {
		t.Fatal("volcengine/doubao-seedance-2-0-260128 missing from merged catalog")
	}
	assertVolcengineVideoTierPricing(t, seedance20, map[string]float64{
		"480p_720p|false": 0.046,
		"480p_720p|true":  0.028,
		"1080p|false":     0.051,
		"1080p|true":      0.031,
		"4k|false":        0.026,
		"4k|true":         0.016,
	})

	if _, ok := details["volcengine"]["doubao-seed-character-251128"]; !ok {
		t.Fatal("incremental refresh must not remove existing volcengine models")
	}
	if _, ok := details["baidu"]["ernie-5.5-flash-preview"]; !ok {
		t.Fatal("incremental refresh must not remove existing baidu models")
	}
	if _, ok := details["black-forest-labs"]["flux-kontext-pro"]; !ok {
		t.Fatal("incremental refresh must not remove existing black-forest-labs models")
	}
}

func assertVolcengineVideoTierPricing(t *testing.T, detail ProviderModelDetail, want map[string]float64) {
	t.Helper()
	if len(detail.PriceComponents) != len(want) {
		t.Fatalf("%s price_components=%d, want %d", detail.Model, len(detail.PriceComponents), len(want))
	}
	base := ResolvedModelPricing{
		Model: detail.Model, Provider: "volcengine", Type: detail.Type,
		InputPrice: detail.InputPrice, OutputPrice: detail.OutputPrice,
		PriceUnit: detail.PriceUnit, Currency: detail.Currency,
		PriceComponents: detail.PriceComponents,
	}
	for key, price := range want {
		separator := strings.LastIndex(key, "|")
		if separator <= 0 {
			t.Fatalf("invalid video tier key %q", key)
		}
		resolution := key[:separator]
		boolValue := key[separator+1:]
		pricing := ResolveVideoRequestPricing(base, map[string]string{
			"mode":        "online",
			"resolution":  resolution,
			"input_video": boolValue,
		})
		if pricing.OutputPrice != price || pricing.PriceUnit != ProviderPriceUnitPer1KTokens || pricing.Currency != ProviderPriceCurrencyCNY {
			t.Fatalf("%s %s pricing = %#v, want output %v", detail.Model, key, pricing, price)
		}
	}
}

func TestProviderCatalogRefresh20261231MigrationIsIdempotent(t *testing.T) {
	versions, err := configuredMigrationVersions(mainVersionedMigrations())
	if err != nil {
		t.Fatalf("main migration versions invalid: %v", err)
	}
	count := 0
	for _, version := range versions {
		if version == "202612311510_refresh_cohere_volcengine_catalog" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("Cohere and Volcengine catalog refresh migration registered %d times, want 1", count)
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
		if candidate.Version == "202612311510_refresh_cohere_volcengine_catalog" {
			current := candidate
			migration = &current
			break
		}
	}
	if migration == nil {
		t.Fatal("Cohere and Volcengine catalog refresh migration is not registered")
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
		unit, currency  string
	}{
		{"cohere", "command-r-08-2024", 0.15, 0.6, ProviderPriceUnitPer1MTokens, ProviderPriceCurrencyUSD},
		{"cohere", "command-r-plus-08-2024", 2.5, 10, ProviderPriceUnitPer1MTokens, ProviderPriceCurrencyUSD},
		{"volcengine", "doubao-seed-character-260628", 0.8, 2, ProviderPriceUnitPer1MTokens, ProviderPriceCurrencyCNY},
		{"volcengine", "doubao-seedance-2-6-261215", 0, 70, ProviderPriceUnitPer1MTokens, ProviderPriceCurrencyCNY},
	} {
		var row ProviderModel
		if err := db.First(&row, "provider = ? AND model = ?", testCase.provider, testCase.model).Error; err != nil {
			t.Fatalf("load %s/%s: %v", testCase.provider, testCase.model, err)
		}
		if row.InputPrice != testCase.input || row.OutputPrice != testCase.output ||
			row.PriceUnit != testCase.unit || row.Currency != testCase.currency ||
			row.Status != ProviderModelStatusActive || row.IsDeleted {
			t.Fatalf("%s/%s stored entry = %#v", testCase.provider, testCase.model, row)
		}
	}
	var seedance20Components int64
	if err := db.Model(&ProviderModelPriceComponent{}).
		Where("provider = ? AND model = ?", "volcengine", "doubao-seedance-2-0-260128").
		Count(&seedance20Components).Error; err != nil {
		t.Fatal(err)
	}
	if seedance20Components != 6 {
		t.Fatalf("volcengine/doubao-seedance-2-0-260128 stored components=%d, want 6", seedance20Components)
	}
	var firstModelCount, firstComponentCount, secondModelCount, secondComponentCount int64
	if err := db.Model(&ProviderModel{}).Where("provider IN ?", []string{"cohere", "volcengine"}).Count(&firstModelCount).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&ProviderModelPriceComponent{}).Where("provider IN ?", []string{"cohere", "volcengine"}).Count(&firstComponentCount).Error; err != nil {
		t.Fatal(err)
	}
	if err := migration.Up(db); err != nil {
		t.Fatalf("reapply catalog refresh again: %v", err)
	}
	if err := db.Model(&ProviderModel{}).Where("provider IN ?", []string{"cohere", "volcengine"}).Count(&secondModelCount).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&ProviderModelPriceComponent{}).Where("provider IN ?", []string{"cohere", "volcengine"}).Count(&secondComponentCount).Error; err != nil {
		t.Fatal(err)
	}
	if firstModelCount != secondModelCount || firstComponentCount != secondComponentCount {
		t.Fatalf("catalog refresh not idempotent: models %d->%d, components %d->%d", firstModelCount, secondModelCount, firstComponentCount, secondComponentCount)
	}
	if firstComponentCount == 0 {
		t.Fatal("expected stored price components")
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
