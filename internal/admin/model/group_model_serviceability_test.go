package model

import (
	"testing"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func newGroupModelServiceabilityTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=private"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(
		&ProviderModel{}, &GroupCatalog{}, &GroupModel{}, &GroupModelChannel{}, &GroupChannel{}, &PlatformChannel{},
		&ChannelModel{}, &ChannelModelEndpoint{}, &ChannelModelEndpointTestResult{}, &ChannelModelPriceComponent{},
	); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return db
}

func seedServiceableGroupModel(t *testing.T, db *gorm.DB) {
	t.Helper()
	if err := db.Create(&ProviderModel{Provider: "openai", Model: "gpt-serviceable", Tags: ProviderModelTagText, SupportedEndpoints: ChannelModelEndpointResponses}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&GroupCatalog{Id: "group-1", Name: "Group 1", Enabled: true}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&GroupModel{
		Group: "group-1", Model: "gpt-serviceable", Provider: "openai", Enabled: true,
		PricingConfigured: true, InputPrice: 1, OutputPrice: 2,
		PriceUnit: ProviderPriceUnitPer1MTokens, Currency: BillingCurrencyCodeYYC,
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&GroupModelChannel{Group: "group-1", Model: "gpt-serviceable", ChannelId: "channel-1", UpstreamModel: "gpt-serviceable"}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&GroupChannel{Group: "group-1", ChannelId: "channel-1", Enabled: true}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&PlatformChannel{Id: "channel-1", Name: "OpenAI", Protocol: "openai", Status: ChannelStatusEnabled}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&ChannelModel{ChannelId: "channel-1", Model: "gpt-serviceable", UpstreamModel: "gpt-serviceable", Selected: true, PublishEnabled: true, Endpoint: ChannelModelEndpointResponses}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&ChannelModelEndpoint{ChannelId: "channel-1", Model: "gpt-serviceable", Endpoint: ChannelModelEndpointResponses, Adapter: ChannelEndpointAdapterResponses, Enabled: true}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&ChannelModelEndpointTestResult{ChannelId: "channel-1", Model: "gpt-serviceable", Endpoint: ChannelModelEndpointResponses, LastTestStatus: ChannelModelEndpointTestStatusSuccess, LastSupported: true}).Error; err != nil {
		t.Fatal(err)
	}
}

func TestEvaluateGroupModelServiceabilityRequiresPrice(t *testing.T) {
	db := newGroupModelServiceabilityTestDB(t)
	seedServiceableGroupModel(t, db)
	db.Model(&GroupModel{}).Where(`"group" = ? AND model = ?`, "group-1", "gpt-serviceable").Updates(map[string]any{"pricing_configured": false})
	status, err := EvaluateGroupModelServiceabilityWithDB(db, "group-1", "gpt-serviceable", ChannelModelEndpointResponses)
	if err != nil {
		t.Fatal(err)
	}
	if status.Available || status.Reason != GroupModelServiceabilityReasonPricingMissing {
		t.Fatalf("status=%+v, want missing pricing", status)
	}
}

func TestEvaluateGroupModelServiceabilityRequiresEnabledEndpoint(t *testing.T) {
	db := newGroupModelServiceabilityTestDB(t)
	seedServiceableGroupModel(t, db)
	status, err := EvaluateGroupModelServiceabilityWithDB(db, "group-1", "gpt-serviceable", ChannelModelEndpointResponses)
	if err != nil {
		t.Fatal(err)
	}
	if !status.Available || status.ChannelCount != 1 || status.EndpointCount != 1 {
		t.Fatalf("serviceable status=%+v", status)
	}
	if err := db.Model(&ChannelModelEndpoint{}).Where("channel_id = ?", "channel-1").Update("enabled", false).Error; err != nil {
		t.Fatal(err)
	}
	status, err = EvaluateGroupModelServiceabilityWithDB(db, "group-1", "gpt-serviceable", ChannelModelEndpointResponses)
	if err != nil {
		t.Fatal(err)
	}
	if status.Available || status.Reason != GroupModelServiceabilityReasonNoEndpoint {
		t.Fatalf("status=%+v, want no endpoint", status)
	}
}

func TestGroupModelServiceabilityFollowsChannelRecoveryDespiteFailedProbe(t *testing.T) {
	db := newGroupModelServiceabilityTestDB(t)
	seedServiceableGroupModel(t, db)
	if err := db.Model(&ChannelModelEndpointTestResult{}).Where("channel_id = ?", "channel-1").
		Updates(map[string]any{"last_test_status": ChannelModelEndpointTestStatusFailed, "last_supported": false, "last_error": "HTTP 402"}).Error; err != nil {
		t.Fatal(err)
	}
	for _, status := range []int{ChannelStatusAutoDisabled, ChannelStatusEnabled} {
		if err := db.Model(&PlatformChannel{}).Where("id = ?", "channel-1").Update("status", status).Error; err != nil {
			t.Fatal(err)
		}
		for _, path := range []string{"", ChannelModelEndpointResponses} {
			state, err := EvaluateGroupModelServiceabilityWithDB(db, "group-1", "gpt-serviceable", path)
			if err != nil {
				t.Fatal(err)
			}
			want := status == ChannelStatusEnabled
			if state.Available != want || state.Channels["channel-1"][ChannelModelEndpointResponses] != want {
				t.Fatalf("channel status=%d path=%q state=%+v, want available=%t", status, path, state, want)
			}
		}
	}
}

func TestFailedProbeOnlyBlocksNewPublication(t *testing.T) {
	row := ChannelModel{Selected: true, PublishEnabled: true}
	state := channelModelEndpointState{Enabled: map[string]bool{ChannelModelEndpointResponses: true}}
	for _, support := range []map[string]bool{nil, {ChannelModelEndpointResponses: false}} {
		if got := ResolveChannelModelPublishStatus(row, state, support); got != ChannelModelPublishStatusPublished {
			t.Errorf("published model with probe=%v returned %q", support, got)
		}
		unpublished := ChannelModel{Selected: true}
		if got := ResolveChannelModelPublishStatus(unpublished, state, support); got != ChannelModelPublishStatusPendingTest {
			t.Errorf("unpublished model with probe=%v returned %q", support, got)
		}
	}
	if got := ResolveChannelModelPublishStatus(row, channelModelEndpointState{}, nil); got != ChannelModelPublishStatusPendingConfig {
		t.Errorf("model with no enabled endpoint returned %q", got)
	}
}

func TestEvaluateGroupModelServiceabilityChecksRequestedEndpoint(t *testing.T) {
	db := newGroupModelServiceabilityTestDB(t)
	seedServiceableGroupModel(t, db)
	status, err := EvaluateGroupModelServiceabilityWithDB(db, "group-1", "gpt-serviceable", ChannelModelEndpointChat)
	if err != nil {
		t.Fatal(err)
	}
	if status.Available || status.Reason != GroupModelServiceabilityReasonNoEndpoint {
		t.Fatalf("status=%+v, want chat endpoint unavailable", status)
	}
}

func TestGroupModelReadinessRespectsOfficialScopeAndExplicitFreePrice(t *testing.T) {
	db := newGroupModelServiceabilityTestDB(t)
	seedServiceableGroupModel(t, db)
	check := func(reason string) {
		t.Helper()
		state, err := EvaluateGroupModelServiceabilityWithDB(db, "group-1", "gpt-serviceable", "")
		if err != nil || state.Reason != reason || state.Available != (reason == "") {
			t.Fatalf("state=%+v err=%v", state, err)
		}
	}
	if err := db.Model(&GroupModel{}).Where("model=?", "gpt-serviceable").Updates(map[string]any{"input_price": 0, "output_price": 0}).Error; err != nil {
		t.Fatal(err)
	}
	check("")
	if err := db.Model(&ProviderModel{}).Where("provider=?", "openai").Update("supported_endpoints", ChannelModelEndpointChat).Error; err != nil {
		t.Fatal(err)
	}
	check(GroupModelServiceabilityReasonNoEndpoint)
	if err := db.Model(&GroupChannel{}).Where("channel_id=?", "channel-1").Update("enabled", false).Error; err != nil {
		t.Fatal(err)
	}
	check(GroupModelServiceabilityReasonNoChannel)
}
