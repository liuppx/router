package model

import (
	"fmt"
	"testing"
	"time"
)

func TestPostgresNodeFulfillmentAudit(t *testing.T) {
	db, _ := postgresTestPools(t)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	check(db.AutoMigrate(&TopupOrder{}, &UserBalanceLot{}, &UserBalanceLotTransaction{}, &NodeRefundEvent{}, &UserPackageSubscription{}))
	check(migrateNodeFulfillmentAudit(db))
	check(migrateNodeGatewayAudit(db))
	start := time.Now().Unix()
	check(db.Model(&NodeAuditState{}).Where("id=1").Updates(map[string]any{"enabled_at": start, "through": start}).Error)
	check(migrateNodeFulfillmentAudit(db))
	midnight := (start+28800)/86400*86400 - 28800
	day := func(n int64) int64 { return midnight + n*86400 + 600 }
	run := func(n, orders, open int64) {
		t.Helper()
		check(RunNodeFulfillmentAudit(db, day(n)))
		s, count, err := NodeFulfillmentSummary(db)
		check(err)
		if count != open || s.Orders != orders || s.FailedAt != 0 || s.Through != day(n)-600 || s.EnabledAt != start {
			t.Fatalf("day %d open=%d want=%d state=%+v want orders=%d", n, count, open, s, orders)
		}
	}
	// Created before activation, even though its status changes later.
	o := TopupOrder{Id: "old", TransactionID: "old", Source: TopupOrderSourceTopUpAPI, ProviderName: nodePaymentProviderName, Status: TopupOrderStatusFulfilled, CreatedAt: start - 1, UpdatedAt: start}
	check(db.Create(&o).Error)
	run(1, 0, 0)
	for i := range 101 {
		id := fmt.Sprintf("order%03d", i)
		o = TopupOrder{Id: id, UserID: "buyer", TransactionID: id, Source: TopupOrderSourceTopUpAPI, ProviderName: nodePaymentProviderName,
			NodeMerchantID: "merchant", NodeGateway: "gateway", ProviderOrderID: id, Amount: 1, Currency: "CNY", Quota: 100,
			BusinessType: TopupOrderBusinessBalance, Status: TopupOrderStatusCreated, CreatedAt: day(1), UpdatedAt: day(1)}
		check(db.Create(&o).Error)
	}
	check(db.Model(&o).UpdateColumns(map[string]any{"status": "fulfilled", "redeemed_at": day(1)}).Error)
	check(db.Migrator().RenameTable("node_refund_events", "offline_events"))
	if RunNodeFulfillmentAudit(db, day(2)) == nil {
		t.Fatal("incomplete evidence advanced audit")
	}
	state, _, err := NodeFulfillmentSummary(db)
	check(err)
	if state.FailedAt == 0 || state.Through != day(1)-600 {
		t.Fatalf("lost checkpoint %+v", state)
	}
	check(db.Migrator().RenameTable("offline_events", "node_refund_events"))
	run(3, 101, 2)
	run(3, 101, 2)
	run(4, 1, 2)
	lot, _, err := CreditUserBalanceLotWithDB(db, UserBalanceLotCreditInput{SourceType: UserBalanceLotSourceTopup, SourceID: o.Id, UserID: o.UserID, TotalAmount: 100, GrantedAt: day(1)})
	check(err)
	check(db.Model(&lot).UpdateColumns(map[string]any{"used_amount": 100, "remaining_amount": 0, "status": UserBalanceLotStatusExpired}).Error)
	run(5, 1, 0)
	run(6, 0, 0)
	r := NodeRefundEvent{MerchantID: "merchant", Gateway: "gateway", TradeNo: o.Id, RefundNo: "r", State: "verified", AmountMinor: 40, CreatedAt: day(6), UpdatedAt: day(6)}
	check(db.Create(&r).Error)
	check(db.Model(&o).UpdateColumn("node_refunded_minor", 40).Error)
	run(7, 1, 1)
	var issue NodeAuditIssue
	check(db.Where("resolved_at=0").First(&issue).Error)
	if issue.Reason != "refund_granted" {
		t.Fatalf("unexpected refund issue %+v", issue)
	}
	check(db.Model(&o).UpdateColumn("node_refunded_minor", 50).Error)
	run(8, 1, 2)
	check(db.First(&lot).Error)
	if lot.RemainingAmount != 0 || lot.UsedAmount != 100 {
		t.Fatal("audit changed credit")
	}
}
