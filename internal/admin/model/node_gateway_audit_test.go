package model

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yeying-community/router/common/config"
)

func TestNodeGatewayAuditKeepsIndependentCheckpointsOnPaginationFailure(t *testing.T) {
	db, _ := postgresTestPools(t)
	if err := db.AutoMigrate(&TopupOrder{}, &NodeRefundEvent{}); err != nil {
		t.Fatal(err)
	}
	if err := migrateNodeGatewayAudit(db); err != nil {
		t.Fatal(err)
	}
	now := time.Now().Unix()
	start := now - 3600
	if err := db.Model(&NodeGatewayAuditCheckpoint{}).Where("id IN ?", []string{nodeMerchantAuditTransaction, nodeMerchantAuditRefund}).Updates(map[string]any{
		"enabled_at": start, "through": start, "failed_at": 0, "checked_at": 0,
	}).Error; err != nil {
		t.Fatal(err)
	}
	previousMode, previousURL, previousMerchant, previousSecret := config.TopUpMode, config.TopUpNodeURL, config.TopUpNodeMerchantID, config.TopUpNodeMerchantSecret
	config.TopUpMode = config.TopUpModeNode
	config.TopUpNodeMerchantID = "pm_audit_test"
	config.TopUpNodeMerchantSecret = "audit-test-secret"
	var secondPageFailed atomic.Bool
	secondPageFailed.Store(true)
	var transactionCalls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer r.Body.Close()
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode signed body: %v", err)
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		if !VerifyNodePaymentSignature(r.Header.Get("X-Payment-Merchant"), r.Header.Get("X-Payment-Timestamp"),
			r.Header.Get("X-Payment-Nonce"), body, r.Header.Get("X-Payment-Signature"), config.TopUpNodeMerchantSecret) {
			http.Error(w, "bad signature", http.StatusUnauthorized)
			return
		}
		changedUntil, _ := body["changedUntil"].(string)
		if r.URL.Path == nodePaymentTransactionsListPath {
			call := transactionCalls.Add(1)
			if body["cursor"] == "next-page" && secondPageFailed.CompareAndSwap(true, false) {
				http.Error(w, "temporarily unavailable", http.StatusServiceUnavailable)
				return
			}
			if body["cursor"] == "next-page" {
				_, _ = fmt.Fprintf(w, `{"code":0,"message":"ok","data":{"items":[{"tradeNo":"trade-node-only","externalOrderId":"missing-router-order","amountMinor":"100","currency":"CNY","status":"paid","channel":"wechat","updatedAt":"%s"}],"nextCursor":"","hasMore":false,"changedUntil":"%s"}}`, time.Unix(now-400, 0).UTC().Format("2006-01-02T15:04:05.000Z"), changedUntil)
				return
			}
			if call > 2 {
				_, _ = fmt.Fprintf(w, `{"code":0,"message":"ok","data":{"items":[{"tradeNo":"trade-node-only","externalOrderId":"missing-router-order","amountMinor":"100","currency":"CNY","status":"paid","channel":"wechat","updatedAt":"%s"}],"nextCursor":"","hasMore":false,"changedUntil":"%s"}}`, time.Unix(now-400, 0).UTC().Format("2006-01-02T15:04:05.000Z"), changedUntil)
				return
			}
			_, _ = fmt.Fprintf(w, `{"code":0,"message":"ok","data":{"items":[],"nextCursor":"next-page","hasMore":true,"changedUntil":"%s"}}`, changedUntil)
			return
		}
		_, _ = fmt.Fprintf(w, `{"code":0,"message":"ok","data":{"items":[],"nextCursor":"","hasMore":false,"changedUntil":"%s"}}`, changedUntil)
	}))
	config.TopUpNodeURL = server.URL
	t.Cleanup(func() {
		server.Close()
		config.TopUpMode, config.TopUpNodeURL, config.TopUpNodeMerchantID, config.TopUpNodeMerchantSecret = previousMode, previousURL, previousMerchant, previousSecret
	})

	if err := RunNodeGatewayAudit(db, now); err == nil {
		t.Fatal("expected a second-page failure")
	}
	var trades, refunds NodeGatewayAuditCheckpoint
	if err := db.First(&trades, "id=?", nodeMerchantAuditTransaction).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.First(&refunds, "id=?", nodeMerchantAuditRefund).Error; err != nil {
		t.Fatal(err)
	}
	if trades.Through != start || trades.FailedAt != now {
		t.Fatalf("transaction checkpoint advanced on failure: %+v", trades)
	}
	if refunds.Through != now-nodeMerchantAuditOverlap || refunds.FailedAt != 0 {
		t.Fatalf("refund checkpoint did not advance independently: %+v", refunds)
	}
	if err := RunNodeGatewayAudit(db, now); err != nil {
		t.Fatal(err)
	}
	if err := db.First(&trades, "id=?", nodeMerchantAuditTransaction).Error; err != nil {
		t.Fatal(err)
	}
	if trades.Through != now-nodeMerchantAuditOverlap || trades.FailedAt != 0 {
		t.Fatalf("transaction checkpoint did not recover: %+v", trades)
	}
	var snapshot NodeMerchantRecord
	if err := db.First(&snapshot, "merchant_id=? AND resource_type=? AND record_id=?", config.TopUpNodeMerchantID, nodeMerchantAuditTransaction, "trade-node-only").Error; err != nil {
		t.Fatal(err)
	}
	var issue NodeMerchantAuditIssue
	if err := db.First(&issue, "merchant_id=? AND resource_type=? AND record_id=? AND reason=?", config.TopUpNodeMerchantID, nodeMerchantAuditTransaction, "trade-node-only", "node_only_transaction").Error; err != nil {
		t.Fatal(err)
	}
	if issue.ResolvedAt != 0 || issue.OrderID != "" {
		t.Fatalf("unexpected Node-only issue: %+v", issue)
	}
}
