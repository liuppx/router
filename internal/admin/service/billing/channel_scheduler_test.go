package billing

import (
	"testing"

	"github.com/yeying-community/router/internal/admin/model"
)

func TestShouldAutoRefreshChannelBillingIncludesAutoDisabledForReconciliation(t *testing.T) {
	channel := &model.PlatformChannel{Id: "channel-1", Status: model.ChannelStatusAutoDisabled}

	if !shouldAutoRefreshChannelBilling(channel) {
		t.Fatalf("auto-disabled channel should be included in billing reconciliation")
	}
}

func TestShouldAutoRefreshChannelBillingIncludesEnabled(t *testing.T) {
	channel := &model.PlatformChannel{Id: "channel-1", Status: model.ChannelStatusEnabled}

	if !shouldAutoRefreshChannelBilling(channel) {
		t.Fatalf("enabled channel should be auto-refreshed")
	}
}

func TestShouldAutoRefreshChannelBillingSkipsManualDisabled(t *testing.T) {
	channel := &model.PlatformChannel{Id: "channel-1", Status: model.ChannelStatusManuallyDisabled}

	if shouldAutoRefreshChannelBilling(channel) {
		t.Fatalf("manually disabled channel should not be auto-refreshed")
	}
}

func TestSupportsProviderUsageSync(t *testing.T) {
	usageAdapters := map[string]struct{}{
		"aixhan": {},
	}
	for _, source := range []string{"", "manual", "unsupported", "builtin_balance"} {
		if supportsProviderUsageSync(source, usageAdapters) {
			t.Fatalf("supportsProviderUsageSync(%q) = true", source)
		}
	}
	for _, source := range []string{"aixhan", "AIXHAN"} {
		if !supportsProviderUsageSync(source, usageAdapters) {
			t.Fatalf("supportsProviderUsageSync(%q) = false", source)
		}
	}
	if supportsProviderUsageSync("deepseek", usageAdapters) {
		t.Fatal("DeepSeek without usage capability must not be scheduled")
	}
	if supportsProviderUsageSync("custom_adapter", usageAdapters) {
		t.Fatal("unknown adapters without usage capability must not be scheduled")
	}
}
