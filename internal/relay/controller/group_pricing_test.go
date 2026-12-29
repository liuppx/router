package controller

import (
	"testing"

	adminmodel "github.com/yeying-community/router/internal/admin/model"
	relaychannel "github.com/yeying-community/router/internal/relay/channel"
	"github.com/yeying-community/router/internal/relay/meta"
)

func TestMappedRequestGroupPricing(t *testing.T) {
	db := newRelayEndpointBindingTestDB(t)
	if err := db.AutoMigrate(&adminmodel.GroupModel{}, &adminmodel.GroupModelPriceComponent{}); err != nil {
		t.Fatal(err)
	}
	// A native name can also be sold independently. Charging its price would
	// silently bill the wrong product even when both lookups succeed.
	for model, price := range map[string]float64{"public-alias": 12, "native-a": 99} {
		if err := db.Create(&adminmodel.GroupModel{
			Group: "group-1", Model: model, Enabled: true, PricingConfigured: true,
			InputPrice: price, PriceUnit: adminmodel.ProviderPriceUnitPer1MTokens,
		}).Error; err != nil {
			t.Fatal(err)
		}
	}
	m := &meta.Meta{Group: "group-1", OriginModelName: "public-alias", ChannelId: "platform"}
	for _, upstream := range []string{"native-a", "native-b"} {
		m.ActualModelName = upstream
		price, err := resolveMappedRequestBillingPricing(m)
		if err != nil || price.Model != "public-alias" || price.InputPrice != 12 || price.Source != "group_price" {
			t.Fatalf("upstream %q: price=%+v err=%v", upstream, price, err)
		}
		if m.ActualModelName != upstream {
			t.Fatalf("upstream changed to %q", m.ActualModelName)
		}
	}
	m.OriginModelName, m.ActualModelName = "unpriced-alias", "native-a"
	if _, err := resolveMappedRequestBillingPricing(m); err == nil {
		t.Fatal("a missing group price must not fall back to the upstream price")
	}
}

func TestMappedRequestChannelPricing(t *testing.T) {
	input := 42.0
	for _, m := range []*meta.Meta{
		{PersonalChannelID: "personal-1"},
		{CommunityOfferID: "offer-1"},
		{ChannelId: "personal:test"},
	} {
		m.OriginModelName, m.ActualModelName = "public-alias", "native-a"
		m.ChannelProtocol = relaychannel.OpenAI
		m.ChannelModelConfigs = []adminmodel.ChannelModel{{
			Model: "native-a", Selected: true, InputPrice: &input,
			PriceUnit: adminmodel.ProviderPriceUnitPer1MTokens,
		}}
		price, err := resolveMappedRequestBillingPricing(m)
		if err != nil || price.Model != "native-a" || price.InputPrice != input || !price.HasChannelOverride {
			t.Fatalf("expected mapped channel pricing, got %+v err=%v", price, err)
		}
	}
}
