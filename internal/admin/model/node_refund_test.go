package model

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/yeying-community/router/common/config"
)

func TestNodeRefundEvidence(t *testing.T) {
	db := newTopupOrderTestDB(t)
	amount := "40"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req map[string]string
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			return
		}
		body := map[string]string{"merchantId": "pm_test", "tradeNo": "trade", "externalOrderId": "order", "status": "partially_refunded", "amountMinor": "100", "currency": "CNY"}
		if r.URL.Path == nodeRefundQueryPath {
			body["refundNo"], body["amountMinor"], body["status"] = req["refundNo"], amount, "succeeded"
		}
		json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": body})
	}))
	defer server.Close()
	setNodePaymentTestConfig(t, server.URL)
	mode := config.TopUpMode
	config.TopUpMode = config.TopUpModeNode
	t.Cleanup(func() { config.TopUpMode = mode })
	order := TopupOrder{Id: "order", UserID: "buyer", Source: TopupOrderSourceTopUpAPI, ProviderName: nodePaymentProviderName, NodeMerchantID: "pm_test", NodeGateway: server.URL, ProviderOrderID: "trade", Amount: 1, Currency: "CNY", Status: TopupOrderStatusPaid}
	if err := db.Create(&order).Error; err != nil {
		t.Fatal(err)
	}
	event := NodeRefundEvent{MerchantID: "pm_test", TradeNo: "trade", RefundNo: "r1", EventID: "refund.succeeded:r1", AmountMinor: 40, RefundedAt: time.Now().UTC().Format(time.RFC3339)}
	if err := db.Exec("CREATE TRIGGER reject_event BEFORE INSERT ON node_refund_events BEGIN SELECT RAISE(ABORT,'failure'); END").Error; err != nil {
		t.Fatal(err)
	}
	if err := RecordNodeRefundWithDB(db, event); err == nil {
		t.Fatal("acknowledged a failed insert")
	}
	if err := db.Exec("DROP TRIGGER reject_event").Error; err != nil {
		t.Fatal(err)
	}
	check := func(state string) {
		t.Helper()
		if err := RecordNodeRefundWithDB(db, event); err != nil {
			t.Fatal(err)
		}
		if err := ReconcileNodeRefundsWithDB(db, 20); err != nil {
			t.Fatal(err)
		}
		got, err := GetTopupOrderByIDWithDB(db, "order", "buyer")
		if err != nil || got.NodeRefundState != state || got.NodeRefundedMinor != 40 || got.Status != TopupOrderStatusPaid {
			t.Fatalf("state=%s minor=%d status=%s err=%v", got.NodeRefundState, got.NodeRefundedMinor, got.Status, err)
		}
	}
	check("refund_partial")
	check("refund_partial")
	event.AmountMinor = 41
	check("refund_conflict")
	event.RefundNo, event.EventID, event.AmountMinor, amount = "r2", "refund.succeeded:r2", 61, "61"
	check("refund_conflict")
	var evidence NodeRefundEvent
	if err := db.Where("refund_no='r2'").Take(&evidence).Error; err != nil || evidence.State != "conflict" {
		t.Fatalf("overflow state=%s err=%v", evidence.State, err)
	}
}

func TestPostgresConcurrentNodeRefundBinding(t *testing.T) {
	a, b := postgresTestPools(t)
	setNodePaymentTestConfig(t, "https://example.invalid")
	if err := a.AutoMigrate(&TopupOrder{}); err != nil {
		t.Fatal(err)
	}
	if err := a.Exec("ALTER TABLE topup_orders DROP COLUMN node_check_until, DROP COLUMN node_refund_state").Error; err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := a.Transaction(migrateNodePaymentChecks); err != nil {
			t.Fatal(err)
		}
	}
	order := TopupOrder{Id: "order", UserID: "buyer", Status: TopupOrderStatusCreated, Source: TopupOrderSourceTopUpAPI, ProviderName: nodePaymentProviderName, NodeMerchantID: "pm_test", NodeGateway: nodeGateway(), NodeRequest: "{}", Amount: 1, Currency: "CNY"}
	if err := a.Create(&order).Error; err != nil {
		t.Fatal(err)
	}
	e := NodeRefundEvent{MerchantID: "pm_test", TradeNo: "trade", RefundNo: "r1", EventID: "refund.succeeded:r1", AmountMinor: 40, RefundedAt: time.Now().UTC().Format(time.RFC3339)}
	r := nodePaymentQueryResponse{TradeNo: "trade", MerchantID: e.MerchantID, ExternalOrderID: order.Id, AmountMinor: "100", Currency: "CNY", Status: "pending"}
	done := make(chan error, 2)
	go func() { done <- RecordNodeRefundWithDB(a, e) }()
	go func() { _, _, err := applyNodeResult(b, order, r, nodePaymentCreatePath, ""); done <- err }()
	for range 2 {
		if err := <-done; err != nil && TopupErrorCode(err) != TopupErrorPaymentRefundReview {
			t.Fatal(err)
		}
	}
	got, err := GetTopupOrderByIDWithDB(a, "order", "buyer")
	if err != nil || got.ProviderOrderID != "trade" || !nodeRefundBlocked(got) {
		t.Fatalf("trade=%q refund=%q err=%v", got.ProviderOrderID, got.NodeRefundState, err)
	}
}
