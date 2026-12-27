package presenter

import (
	"encoding/json"
	"testing"

	"github.com/shopspring/decimal"
	"github.com/yeying-community/router/internal/admin/model"
)

func marshalJSONMap(t *testing.T, value any) map[string]json.RawMessage {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal JSON: %v", err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		t.Fatalf("unmarshal JSON: %v", err)
	}
	return fields
}

func TestNewUserAddsAmountFields(t *testing.T) {
	row := &model.User{
		Id:        "u1",
		UsedQuota: 3400,
	}
	view := NewUser(row)
	if view == nil {
		t.Fatal("NewUser returned nil")
	}
	if view.BalanceAmount != 0 {
		t.Fatalf("balance_amount=%d, want 0", view.BalanceAmount)
	}
	fields := marshalJSONMap(t, view)
	if _, ok := fields["used_amount"]; !ok {
		t.Fatal("used_amount missing from user JSON")
	}
	if _, ok := fields["used_quota"]; ok {
		t.Fatal("used_quota must not be returned")
	}
}

func TestTokenJSONUsesCanonicalAmountFields(t *testing.T) {
	row := &model.Token{
		Id:          "t1",
		Key:         "secret-token-1234",
		RemainQuota: 900,
		UsedQuota:   100,
	}
	fields := marshalJSONMap(t, row)
	for _, key := range []string{"remaining_amount", "used_amount"} {
		if _, ok := fields[key]; !ok {
			t.Fatalf("%s missing from token JSON", key)
		}
	}
	for _, key := range []string{"remain_quota", "used_quota"} {
		if _, ok := fields[key]; ok {
			t.Fatalf("%s must not be returned", key)
		}
	}
}

func TestNewRedemptionAddsAmountField(t *testing.T) {
	row := &model.Redemption{
		Id:                    "r1    ",
		GroupID:               "a    ",
		YYCVersion:            model.YYCLedgerVersionV1,
		QuotaAmountSnapshot:   decimal.NewFromInt(2048),
		QuotaCurrencySnapshot: model.BillingCurrencyCodeYYC,
	}
	view := NewRedemption(row)
	if view == nil {
		t.Fatal("NewRedemption returned nil")
	}
	if view.Id != "r1" || view.GroupID != "a" || row.Id != "r1    " {
		t.Fatal("redemption IDs must be trimmed on the view only")
	}
	if view.CreditAmount != 2048 {
		t.Fatalf("credit_amount=%d, want 2048", view.CreditAmount)
	}
	if view.DisplayCreditAmount != 4096 {
		t.Fatalf("display_credit_amount=%d, want 4096", view.DisplayCreditAmount)
	}
	if !view.QuotaAmountSnapshot.Equal(decimal.NewFromInt(2048)) {
		t.Fatalf("stored quota snapshot changed: %s", view.QuotaAmountSnapshot)
	}
}

func TestNewTopupOrderAddsCurrentUnitAmount(t *testing.T) {
	row := &model.TopupOrder{
		YYCVersion: model.YYCLedgerVersionV1,
		Quota:      125,
	}
	view, err := NewTopupOrder(row)
	if err != nil {
		t.Fatalf("NewTopupOrder: %v", err)
	}
	if view.DisplayCreditAmount != 250 {
		t.Fatalf("display_credit_amount=%d, want 250", view.DisplayCreditAmount)
	}
	if view.Quota != 125 || view.YYCVersion != model.YYCLedgerVersionV1 {
		t.Fatalf("original order snapshot changed: quota=%d version=%d", view.Quota, view.YYCVersion)
	}
}

func TestUserQuotaSummaryJSONUsesAmountFields(t *testing.T) {
	summary := model.UserQuotaSummary{
		UserID: "u1",
		Daily: model.UserDailyQuotaSnapshot{
			Limit:          100,
			ConsumedQuota:  20,
			ReservedQuota:  10,
			RemainingQuota: 70,
		},
		PackageEmergency: model.UserPackageEmergencyQuotaSnapshot{
			Limit:          200,
			ConsumedQuota:  30,
			ReservedQuota:  20,
			RemainingQuota: 150,
		},
	}
	view := summary
	if view.Daily.Limit != summary.Daily.Limit || view.Daily.ConsumedQuota != summary.Daily.ConsumedQuota || view.Daily.ReservedQuota != summary.Daily.ReservedQuota || view.Daily.RemainingQuota != summary.Daily.RemainingQuota {
		t.Fatalf("daily amount fields mismatch: %+v", view.Daily)
	}
	if view.PackageEmergency.Limit != summary.PackageEmergency.Limit || view.PackageEmergency.ConsumedQuota != summary.PackageEmergency.ConsumedQuota || view.PackageEmergency.ReservedQuota != summary.PackageEmergency.ReservedQuota || view.PackageEmergency.RemainingQuota != summary.PackageEmergency.RemainingQuota {
		t.Fatalf("package emergency amount fields mismatch: %+v", view.PackageEmergency)
	}
	fields := marshalJSONMap(t, view.Daily)
	for _, key := range []string{"limit_amount", "consumed_amount", "reserved_amount", "remaining_amount"} {
		if _, ok := fields[key]; !ok {
			t.Fatalf("%s missing from quota snapshot JSON", key)
		}
	}
	for _, key := range []string{"limit", "consumed_quota", "reserved_quota", "remaining_quota"} {
		if _, ok := fields[key]; ok {
			t.Fatalf("%s must not be returned", key)
		}
	}
}

func TestLogStatisticJSONUsesChargeAmount(t *testing.T) {
	row := &model.LogStatistic{
		Day:              "2026-03-31",
		ModelName:        "gpt-5.4",
		RequestCount:     3,
		Quota:            2048,
		PromptTokens:     100,
		CompletionTokens: 200,
	}
	if row.Quota != 2048 {
		t.Fatalf("charge_amount=%d, want 2048", row.Quota)
	}
	fields := marshalJSONMap(t, row)
	if _, ok := fields["charge_amount"]; !ok {
		t.Fatal("charge_amount missing from log statistic JSON")
	}
	if _, ok := fields["quota"]; ok {
		t.Fatal("quota must not be returned from log statistic")
	}
}

func TestNewLogAddsAmountFields(t *testing.T) {
	row := &model.Log{
		Id:                 "l1",
		Quota:              123,
		UserDailyQuota:     45,
		UserEmergencyQuota: 67,
	}
	view := NewLog(row)
	if view == nil {
		t.Fatal("NewLog returned nil")
	}
	if view.Quota != row.Quota || view.UserDailyQuota != row.UserDailyQuota || view.UserEmergencyQuota != row.UserEmergencyQuota {
		t.Fatalf("log amount fields mismatch: %+v", view.Log)
	}
	fields := marshalJSONMap(t, view)
	for _, key := range []string{"charge_amount", "user_daily_charge_amount", "user_emergency_charge_amount"} {
		if _, ok := fields[key]; !ok {
			t.Fatalf("%s missing from log JSON", key)
		}
	}
	for _, key := range []string{"quota", "user_daily_quota", "user_emergency_quota"} {
		if _, ok := fields[key]; ok {
			t.Fatalf("%s must not be returned", key)
		}
	}
}

func TestNewPublicLogOmitsRoutingTopology(t *testing.T) {
	row := &model.Log{
		Id:               "l1",
		RouteDecision:    `{"candidate_channel_ids":["channel-1"],"source":"personal_provider","source_policy":"personal_first"}`,
		FallbackAttempts: `[{"channel_id":"channel-1"}]`,
		UpstreamSource:   "community_package",
		FallbackCount:    1,
	}
	view := NewPublicLog(row)
	if view == nil {
		t.Fatal("NewPublicLog returned nil")
	}
	if view.RouteDecision != "" || view.FallbackAttempts != "" {
		t.Fatalf("public log exposed routing topology: %+v", view.Log)
	}
	if row.RouteDecision == "" || row.FallbackAttempts == "" {
		t.Fatalf("NewPublicLog mutated source row: %+v", row)
	}
	if view.RoutingSummary == nil || view.RoutingSummary.InitialSource != "personal_provider" || view.RoutingSummary.ActualSource != "community_package" || view.RoutingSummary.SourcePolicy != "personal_first" {
		t.Fatalf("public routing summary = %#v", view.RoutingSummary)
	}
	direct := NewPublicLog(&model.Log{Id: "l2", UpstreamSource: "personal_provider"})
	if direct.RoutingSummary == nil || direct.RoutingSummary.InitialSource != "personal_provider" {
		t.Fatalf("direct public routing summary = %#v", direct.RoutingSummary)
	}
}

func TestNewChannelAddsAmountField(t *testing.T) {
	row := &model.PlatformChannel{
		Id:        "c1",
		UsedQuota: 2048,
	}
	view := NewChannel(row)
	if view == nil {
		t.Fatal("NewChannel returned nil")
	}
	fields := marshalJSONMap(t, view)
	if _, ok := fields["used_amount"]; !ok {
		t.Fatal("used_amount missing from platform channel JSON")
	}
	if _, ok := fields["used_quota"]; ok {
		t.Fatal("used_quota must not be returned")
	}
}

func TestNewGroupRemovesQuotaFields(t *testing.T) {
	row := &model.GroupCatalog{
		Id:          "g1",
		Name:        "enterprise",
		Description: "desc",
		Source:      "manual",
		Enabled:     true,
		SortOrder:   3,
		UpdatedAt:   123,
	}
	view := NewGroup(row)
	if view == nil {
		t.Fatal("NewGroup returned nil")
	}
	if view.Id != row.Id || view.Name != row.Name {
		t.Fatalf("group fields mismatch: %+v", view)
	}
}
