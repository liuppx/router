package channel

import (
	"context"
	"fmt"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yeying-community/router/internal/admin/model"
)

func TestFetchBillingUsageClassifiesUnsupportedAdapter(t *testing.T) {
	server := configureBillingServiceForTest(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/internal/billing:usage" {
			t.Fatalf("path=%s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotImplemented)
		_, _ = w.Write([]byte(`{"error":{"code":"BILLING_USAGE_UNSUPPORTED","message":"billing adapter usage query unsupported: deepseek"}}`))
	}, "")
	_ = server
	_, err := fetchBillingUsage(context.Background(), billingServiceUsageRequest{Adapter: "deepseek"})
	if err == nil || !isBillingUsageUnsupportedError(err) || channelProviderUsageErrorCode(err) != billingUsageUnsupportedCode {
		t.Fatalf("error=%v code=%q unsupported=%v", err, channelProviderUsageErrorCode(err), isBillingUsageUnsupportedError(err))
	}
}

func TestIsChannelProviderUsageUnsupportedStateUsesLongCooldown(t *testing.T) {
	state := model.ChannelProviderUsageSyncState{LastError: "usage_unsupported: Billing does not expose usage", UpdatedAt: time.Now().Unix()}
	if !IsChannelProviderUsageUnsupportedState(state, time.Now()) {
		t.Fatal("recent unsupported state should be suppressed")
	}
	state.UpdatedAt = time.Now().Add(-7 * time.Hour).Unix()
	if IsChannelProviderUsageUnsupportedState(state, time.Now()) {
		t.Fatal("expired unsupported state should be eligible for retry")
	}
}

func TestUsageSyncPreservesCursorAndRecovers(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.Log{}, &model.BillingSettlement{}, &model.ProcurementAttribution{}, &model.ChannelProviderUsageRecord{}, &model.ChannelProviderUsageSyncState{}); err != nil {
		t.Fatal(err)
	}
	old, oldLog := model.DB, model.LOG_DB
	model.DB, model.LOG_DB = db, db
	t.Cleanup(func() { model.DB, model.LOG_DB = old, oldLog })
	if err := model.CreateLogWithFinanceRecords(db, &model.Log{Id: "req", Type: model.LogTypeConsume, CreatedAt: 130, ChannelId: "channel", YYCVersion: 2, BillingChargeAmount: 42, BillingProcurementCostStatus: "pending", BillingSettlementTruthMode: "returned_usage_final"}); err != nil {
		t.Fatal(err)
	}
	var requests atomic.Int32
	configureBillingServiceForTest(t, func(w http.ResponseWriter, r *http.Request) {
		if requests.Add(1) == 1 {
			fmt.Fprint(w, `{"error":{"code":"BILLING_USAGE_UNSUPPORTED","message":"unsupported"}}`)
			return
		}
		fmt.Fprint(w, `{"data":{"adapter":"deepseek","records":[{"record_id":"one","model":"deepseek-flash","cost":2,"currency":"CNY"}],"next_cursor":"two"}}`)
	}, "")
	query := billingServiceQueryRequest{ChannelID: "channel", Adapter: "deepseek"}
	state := model.ChannelProviderUsageSyncState{Cursor: "one", LastSuccessAt: 123, ConsecutiveFailures: 2}
	for i := 0; i < 3; i++ {
		result, err := syncUsagePage(context.Background(), query, state)
		if err != nil {
			t.Fatal(err)
		}
		state, err = model.GetChannelProviderUsageSyncStateWithDB(db, query.ChannelID, query.Adapter)
		if err != nil || state.ConsecutiveFailures != 0 {
			t.Fatalf("state=%+v err=%v", state, err)
		}
		if i == 0 {
			if result["status"] != billingUsageUnsupportedCode || state.LastSuccessAt != 123 || state.Cursor != "one" || !IsChannelProviderUsageUnsupportedState(state, time.Now()) {
				t.Fatalf("unsupported=%+v", state)
			}
		} else if state.Cursor != "two" || state.LastError != "" || state.LastSuccessAt <= 123 {
			t.Fatalf("recovered=%+v", state)
		}
	}
	var cost model.ProcurementAttribution
	if err := db.Where("request_log_id=?", "req").Take(&cost).Error; err != nil || cost.Status != "retry" {
		t.Fatalf("cost=%+v err=%v", cost, err)
	}
	var settlement model.BillingSettlement
	if err := db.Where("request_log_id=?", "req").Take(&settlement).Error; err != nil || settlement.ChargeAmount != 42 {
		t.Fatalf("settlement=%+v err=%v", settlement, err)
	}
	var n int64
	if err := db.Model(&model.ChannelProviderUsageRecord{}).Count(&n).Error; err != nil || n != 1 {
		t.Fatalf("records=%d err=%v", n, err)
	}
}
