package topup

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yeying-community/router/common/config"
	"github.com/yeying-community/router/internal/admin/model"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestNodeReconcileOnlyQueriesEligibleOrders(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&model.TopupOrder{}, &model.PeriodicJob{}); err != nil {
		t.Fatal(err)
	}
	savedDB, base, id, secret, mode := model.DB, config.TopUpNodeURL, config.TopUpNodeMerchantID, config.TopUpNodeMerchantSecret, config.TopUpMode
	t.Cleanup(func() {
		model.DB, config.TopUpNodeURL, config.TopUpNodeMerchantID, config.TopUpNodeMerchantSecret, config.TopUpMode = savedDB, base, id, secret, mode
	})
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		fmt.Fprint(w, `{"code":0,"data":{"tradeNo":"order-21","merchantId":"merchant","externalOrderId":"order-21","amountMinor":"100","currency":"CNY","status":"pending"}}`)
	}))
	defer server.Close()
	model.DB, config.TopUpNodeURL, config.TopUpNodeMerchantID, config.TopUpNodeMerchantSecret, config.TopUpMode = db, server.URL, "merchant", "secret", config.TopUpModeNode
	for i := 0; i < 22; i++ {
		key := fmt.Sprintf("order-%02d", i)
		trade := ""
		if i == 21 {
			trade = key
		}
		if err = db.Create(&model.TopupOrder{Id: key, Amount: 1, Currency: "CNY", TransactionID: key, ProviderName: model.NodePaymentProviderName(), ProviderOrderID: trade, UserID: "user", Source: model.TopupOrderSourceTopUpAPI, Status: model.TopupOrderStatusPending, CreatedAt: 1, UpdatedAt: 1}).Error; err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 21; i++ {
		key := fmt.Sprintf("legacy-%02d", i)
		if err = db.Create(&model.TopupOrder{Id: key, TransactionID: key, ProviderName: "old", ProviderOrderID: key, UserID: "user", Source: model.TopupOrderSourceTopUpAPI, Status: model.TopupOrderStatusPending, CreatedAt: 1, UpdatedAt: 1}).Error; err != nil {
			t.Fatal(err)
		}
	}
	runTopupReconcileOnce()
	runTopupReconcileOnce()
	if calls.Load() != 1 {
		t.Fatalf("node requests=%d", calls.Load())
	}
	rows, err := model.ListTopupReconcileSummary(db, time.Now().Unix())
	if err != nil {
		t.Fatal(err)
	}
	var blocked int64
	for _, row := range rows {
		if row.State == "review_required" {
			blocked += row.Count
			if claimed, err := model.ClaimTopupReconcileWarning(db, row, time.Now().Unix(), 900); err != nil || claimed {
				t.Fatalf("cooldown lost: %v %v", claimed, err)
			}
		}
	}
	if blocked != 21 {
		t.Fatalf("rows=%+v", rows)
	}
}
