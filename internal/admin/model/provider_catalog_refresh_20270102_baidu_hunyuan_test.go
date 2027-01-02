package model

import (
	"slices"
	"testing"
)

func TestProviderCatalogRefresh20270102BaiduHunyuanModelsAndPricing(t *testing.T) {
	details := providerMigrationDetailsByProvider(t)

	baidu := details["baidu"]
	ernie, ok := baidu["ernie-5.5-flash-preview"]
	if !ok {
		t.Fatal("baidu/ernie-5.5-flash-preview missing from merged catalog")
	}
	if ernie.Status != ProviderModelStatusActive || ernie.IsDeleted || ernie.Type != ProviderModelTypeText {
		t.Fatalf("baidu/ernie-5.5-flash-preview lifecycle/type = %q/%t/%q", ernie.Status, ernie.IsDeleted, ernie.Type)
	}
	if ernie.InputPrice != 2 || ernie.OutputPrice != 8 ||
		ernie.PriceUnit != ProviderPriceUnitPer1MTokens || ernie.Currency != ProviderPriceCurrencyCNY {
		t.Fatalf("baidu/ernie-5.5-flash-preview base pricing = %#v", ernie)
	}
	if !ProviderModelTagsContain(ernie.Tags, ProviderModelTagReasoning) ||
		!slices.Equal(ernie.SupportedEndpoints, []string{ChannelModelEndpointChat}) {
		t.Fatalf("baidu/ernie-5.5-flash-preview tags/endpoints = %#v/%#v", ernie.Tags, ernie.SupportedEndpoints)
	}
	if ernie.SourceURL != "https://cloud.baidu.com/doc/qianfan/s/wmh4sv6ya" {
		t.Fatalf("baidu/ernie-5.5-flash-preview source_url = %q", ernie.SourceURL)
	}
	spec, ok := ernie.Specification.Endpoints[ChannelModelEndpointChat]
	if !ok || !slices.Equal(spec.InputModalities, []string{"text"}) || !slices.Equal(spec.OutputModalities, []string{"text"}) {
		t.Fatalf("baidu/ernie-5.5-flash-preview specification = %#v", ernie.Specification)
	}
	if len(ernie.PriceComponents) != 5 {
		t.Fatalf("baidu/ernie-5.5-flash-preview price components = %#v", ernie.PriceComponents)
	}
	wantComponents := map[string][3]float64{
		"text\x00time_window=peak":                {2, 8, 0},
		"text\x00time_window=off_peak":            {1, 4, 0},
		"text_cache_read\x00":                     {0.2, 0, 0},
		"text_cache_read\x00time_window=peak":     {0.2, 0, 0},
		"text_cache_read\x00time_window=off_peak": {0.1, 0, 0},
	}
	for _, component := range ernie.PriceComponents {
		key := component.Component + "\x00" + component.Condition
		want, exists := wantComponents[key]
		if !exists {
			t.Fatalf("baidu/ernie-5.5-flash-preview unexpected component %#v", component)
		}
		if component.InputPrice != want[0] || component.OutputPrice != want[1] || component.PriceUnit != ProviderPriceUnitPer1MTokens || component.Currency != ProviderPriceCurrencyCNY {
			t.Fatalf("baidu/ernie-5.5-flash-preview component %q = %#v", key, component)
		}
		if component.PriceWindow != nil || component.EffectiveFrom != "" || component.EffectiveUntil != "" {
			t.Fatalf("baidu/ernie-5.5-flash-preview unresolved window metadata was guessed: %#v", component)
		}
		delete(wantComponents, key)
	}
	if len(wantComponents) != 0 {
		t.Fatalf("baidu/ernie-5.5-flash-preview missing components: %#v", wantComponents)
	}
	peakText, ok := SelectProviderPriceComponent(ernie.PriceComponents, ProviderModelPriceComponentText, map[string]string{"time_window": "peak"})
	if !ok || peakText.InputPrice != 2 || peakText.OutputPrice != 8 || peakText.Condition != "time_window=peak" {
		t.Fatalf("baidu/ernie-5.5-flash-preview peak selection = %#v/%t", peakText, ok)
	}
	offPeakText, ok := SelectProviderPriceComponent(ernie.PriceComponents, ProviderModelPriceComponentText, map[string]string{"time_window": "off_peak"})
	if !ok || offPeakText.InputPrice != 1 || offPeakText.OutputPrice != 4 || offPeakText.Condition != "time_window=off_peak" {
		t.Fatalf("baidu/ernie-5.5-flash-preview off-peak selection = %#v/%t", offPeakText, ok)
	}
	offPeakCache, ok := SelectProviderPriceComponent(ernie.PriceComponents, ProviderModelPriceComponentTextCacheRead, map[string]string{"time_window": "off_peak"})
	if !ok || offPeakCache.InputPrice != 0.1 || offPeakCache.Condition != "time_window=off_peak" {
		t.Fatalf("baidu/ernie-5.5-flash-preview off-peak cache selection = %#v/%t", offPeakCache, ok)
	}

	unrelatedBaidu, ok := baidu["ernie-light-dt-1.0"]
	if !ok || unrelatedBaidu.InputPrice != 8 || unrelatedBaidu.OutputPrice != 28 || unrelatedBaidu.Currency != ProviderPriceCurrencyCNY {
		t.Fatalf("baidu/ernie-light-dt-1.0 changed unexpectedly: %#v", unrelatedBaidu)
	}

	seedByProvider := make(map[string]ProviderSeed)
	for _, seed := range mustLoadProviderMigrationSeeds(t) {
		seedByProvider[seed.Provider] = seed
	}
	hunyuanSeed := seedByProvider["hunyuan"]
	if hunyuanSeed.BaseURL != "https://tokenhub.tencentmaas.com/v1" ||
		hunyuanSeed.OfficialURL != "https://cloud.tencent.com/document/product/1823/130051" ||
		hunyuanSeed.PricingURL != "https://cloud.tencent.com/document/product/1823/130055" {
		t.Fatalf("hunyuan provider metadata = %#v", hunyuanSeed)
	}
	hunyuan := details["hunyuan"]
	for _, want := range []struct {
		model  string
		input  float64
		output float64
		cache  float64
	}{
		{"hy4-flash", 0.5, 2, 0.02},
		{"hy4", 6, 18, 0.3},
	} {
		got, exists := hunyuan[want.model]
		if !exists {
			t.Fatalf("hunyuan/%s missing from merged catalog", want.model)
		}
		if got.Status != ProviderModelStatusActive || got.IsDeleted || got.Type != ProviderModelTypeText {
			t.Fatalf("hunyuan/%s lifecycle/type = %q/%t/%q", want.model, got.Status, got.IsDeleted, got.Type)
		}
		if got.InputPrice != want.input || got.OutputPrice != want.output ||
			got.PriceUnit != ProviderPriceUnitPer1MTokens || got.Currency != ProviderPriceCurrencyCNY {
			t.Fatalf("hunyuan/%s pricing = %#v", want.model, got)
		}
		if got.SourceURL != "https://cloud.tencent.com/document/product/1823/130055" {
			t.Fatalf("hunyuan/%s source_url = %q", want.model, got.SourceURL)
		}
		for _, tag := range []string{ProviderModelTagText, ProviderModelTagReasoning, ProviderModelTagToolCalling, ProviderModelTagVision, ProviderModelTagStructuredOutput} {
			if !ProviderModelTagsContain(got.Tags, tag) {
				t.Fatalf("hunyuan/%s missing tag %q: %#v", want.model, tag, got.Tags)
			}
		}
		if !slices.Equal(got.SupportedEndpoints, []string{ChannelModelEndpointChat, ChannelModelEndpointResponses, ChannelModelEndpointMessages}) {
			t.Fatalf("hunyuan/%s endpoints = %#v", want.model, got.SupportedEndpoints)
		}
		if len(got.PriceComponents) != 1 {
			t.Fatalf("hunyuan/%s price components = %#v", want.model, got.PriceComponents)
		}
		cache := got.PriceComponents[0]
		if cache.Component != ProviderModelPriceComponentTextCacheRead || cache.Condition != "" || cache.InputPrice != want.cache ||
			cache.PriceUnit != ProviderPriceUnitPer1MTokens || cache.Currency != ProviderPriceCurrencyCNY || cache.PriceWindow != nil {
			t.Fatalf("hunyuan/%s cache component = %#v", want.model, cache)
		}
		for _, endpoint := range []string{ChannelModelEndpointChat, ChannelModelEndpointResponses, ChannelModelEndpointMessages} {
			endpointSpec, exists := got.Specification.Endpoints[endpoint]
			if !exists || !slices.Equal(endpointSpec.InputModalities, []string{"image", "text"}) || !slices.Equal(endpointSpec.OutputModalities, []string{"text"}) {
				t.Fatalf("hunyuan/%s %s specification = %#v", want.model, endpoint, endpointSpec)
			}
		}
	}

	unrelatedHunyuan, ok := hunyuan["Hunyuan-Image"]
	if !ok || unrelatedHunyuan.InputPrice != 0.2 || unrelatedHunyuan.PriceUnit != ProviderPriceUnitPerImage || unrelatedHunyuan.IsDeleted {
		t.Fatalf("hunyuan/Hunyuan-Image changed unexpectedly: %#v", unrelatedHunyuan)
	}
}

func TestProviderCatalogRefresh20270102BaiduHunyuanMigrationIsIdempotent(t *testing.T) {
	const version = "202701021600_refresh_baidu_hunyuan_catalog"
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
		t.Fatalf("Baidu and Hunyuan catalog refresh migration registered %d times, want 1", count)
	}

	db := newProviderMigrationTestDB(t)
	if err := db.AutoMigrate(&ProviderModel{}, &ProviderModelPriceComponent{}); err != nil {
		t.Fatal(err)
	}
	for _, row := range []ProviderModel{
		{
			Provider: "baidu", Model: "manual-unrelated-baidu", Tags: ProviderModelTypeText,
			Status: ProviderModelStatusActive, Source: "manual", InputPrice: 42, OutputPrice: 84,
			PriceUnit: ProviderPriceUnitPer1MTokens, Currency: ProviderPriceCurrencyCNY,
		},
		{
			Provider: "hunyuan", Model: "manual-unrelated-hunyuan", Tags: ProviderModelTypeText,
			Status: ProviderModelStatusActive, Source: "manual", InputPrice: 21, OutputPrice: 42,
			PriceUnit: ProviderPriceUnitPer1MTokens, Currency: ProviderPriceCurrencyCNY,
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
		t.Fatal("Baidu and Hunyuan catalog refresh migration is not registered")
	}
	for range 2 {
		if err := runVersionedMigrations(db, migrationScopeMain, []versionedMigration{*migration}); err != nil {
			t.Fatalf("apply catalog refresh: %v", err)
		}
	}
	if err := migration.Up(db); err != nil {
		t.Fatalf("reapply catalog refresh: %v", err)
	}

	var hunyuanProvider Provider
	if err := db.First(&hunyuanProvider, "id = ?", "hunyuan").Error; err != nil {
		t.Fatalf("load hunyuan provider: %v", err)
	}
	if hunyuanProvider.BaseURL != "https://tokenhub.tencentmaas.com/v1" ||
		hunyuanProvider.OfficialURL != "https://cloud.tencent.com/document/product/1823/130051" ||
		hunyuanProvider.PricingURL != "https://cloud.tencent.com/document/product/1823/130055" {
		t.Fatalf("hunyuan provider stored metadata = %#v", hunyuanProvider)
	}

	for _, testCase := range []struct {
		provider, model string
		input, output   float64
	}{
		{"hunyuan", "hy4-flash", 0.5, 2},
		{"hunyuan", "hy4", 6, 18},
		{"baidu", "ernie-5.5-flash-preview", 2, 8},
		{"baidu", "ernie-light-dt-1.0", 8, 28},
	} {
		var row ProviderModel
		if err := db.First(&row, "provider = ? AND model = ?", testCase.provider, testCase.model).Error; err != nil {
			t.Fatalf("load %s/%s: %v", testCase.provider, testCase.model, err)
		}
		if row.InputPrice != testCase.input || row.OutputPrice != testCase.output ||
			row.PriceUnit != ProviderPriceUnitPer1MTokens || row.Currency != ProviderPriceCurrencyCNY ||
			row.Status != ProviderModelStatusActive || row.IsDeleted || row.Source != "migration" {
			t.Fatalf("%s/%s stored entry = %#v", testCase.provider, testCase.model, row)
		}
	}

	var firstModelCount, firstComponentCount, secondModelCount, secondComponentCount int64
	if err := db.Model(&ProviderModel{}).Where("provider IN ?", []string{"baidu", "hunyuan"}).Count(&firstModelCount).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&ProviderModelPriceComponent{}).Where("provider IN ?", []string{"baidu", "hunyuan"}).Count(&firstComponentCount).Error; err != nil {
		t.Fatal(err)
	}
	if err := migration.Up(db); err != nil {
		t.Fatalf("reapply catalog refresh again: %v", err)
	}
	if err := db.Model(&ProviderModel{}).Where("provider IN ?", []string{"baidu", "hunyuan"}).Count(&secondModelCount).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&ProviderModelPriceComponent{}).Where("provider IN ?", []string{"baidu", "hunyuan"}).Count(&secondComponentCount).Error; err != nil {
		t.Fatal(err)
	}
	if firstModelCount != secondModelCount || firstComponentCount != secondComponentCount {
		t.Fatalf("Baidu/Hunyuan refresh not idempotent: models %d->%d, components %d->%d", firstModelCount, secondModelCount, firstComponentCount, secondComponentCount)
	}
	if firstModelCount != 16 || firstComponentCount != 10 {
		t.Fatalf("Baidu/Hunyuan rows = %d model(s), %d component(s), want 16 and 10", firstModelCount, firstComponentCount)
	}

	for _, testCase := range []struct {
		provider, model string
		input           float64
	}{
		{"baidu", "manual-unrelated-baidu", 42},
		{"hunyuan", "manual-unrelated-hunyuan", 21},
	} {
		var manual ProviderModel
		if err := db.First(&manual, "provider = ? AND model = ?", testCase.provider, testCase.model).Error; err != nil {
			t.Fatalf("load manual %s/%s: %v", testCase.provider, testCase.model, err)
		}
		if manual.InputPrice != testCase.input || manual.Source != "manual" {
			t.Fatalf("catalog refresh changed manual row %s/%s: %#v", testCase.provider, testCase.model, manual)
		}
	}

	var storedComponents []ProviderModelPriceComponent
	if err := db.Where("provider = ? AND model = ?", "baidu", "ernie-5.5-flash-preview").Order("sort_order asc").Find(&storedComponents).Error; err != nil {
		t.Fatal(err)
	}
	if len(storedComponents) != 5 {
		t.Fatalf("stored baidu/ernie-5.5-flash-preview components = %#v", storedComponents)
	}
	if db.Migrator().HasTable(&ChannelModel{}) || db.Migrator().HasTable(&ChannelModelEndpoint{}) ||
		db.Migrator().HasTable(&GroupModel{}) || db.Migrator().HasTable(&GroupModelChannel{}) {
		t.Fatal("catalog migration must not create or change channel or group configuration")
	}
}
