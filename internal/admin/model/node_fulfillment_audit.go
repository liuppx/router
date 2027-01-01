package model

import (
	"database/sql"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// A renewal changes an existing subscription. Keep one immutable receipt per order.
type NodePackageGrant struct {
	OrderID                                 string `gorm:"primaryKey;type:char(36)"`
	SubscriptionID                          string `gorm:"type:char(36);index"`
	UserID, GroupID, PackageID, Operation   string
	PreviousExpiresAt, StartedAt, ExpiresAt int64
	PeriodLimit                             int64
	QuotaMetric                             string
	CreatedAt                               int64 `gorm:"index"`
}

func fulfillPackageOrder(tx *gorm.DB, order TopupOrder, now int64) error {
	var sub UserPackageSubscription
	var err error
	op := resolveTopupOrderOperationType(TopupOrderBusinessPackage, order.OperationType)
	switch op {
	case TopupOrderOperationRenew:
		sub, err = RenewServicePackageForUserWithDB(tx, order.PackageID, order.UserID, now)
	case TopupOrderOperationUpgrade:
		sub, err = UpgradeServicePackageForUserWithDB(tx, order.PackageID, order.UserID, now)
	default:
		sub, err = AssignServicePackageToUserWithDB(tx, order.PackageID, order.UserID, now)
	}
	if err != nil || !isNodeTopupOrder(order) {
		return err
	}
	return tx.Create(&NodePackageGrant{
		OrderID: order.Id, SubscriptionID: strings.TrimSpace(sub.Id), UserID: strings.TrimSpace(sub.UserID),
		GroupID: strings.TrimSpace(sub.GroupID), PackageID: strings.TrimSpace(sub.PackageID), Operation: op,
		PreviousExpiresAt: sub.previousExpiresAt, StartedAt: sub.StartedAt, ExpiresAt: sub.ExpiresAt,
		PeriodLimit: sub.PeriodLimit, QuotaMetric: sub.QuotaMetric, CreatedAt: now,
	}).Error
}

// Through is exclusive and advances only when all evidence has been read.
type NodeAuditState struct {
	ID        int   `gorm:"primaryKey" json:"-"`
	EnabledAt int64 `json:"enabled_at"`
	FromAt    int64 `json:"from_at"`
	Through   int64 `json:"through"`
	CheckedAt int64 `json:"checked_at"`
	FailedAt  int64 `json:"failed_at"`
	Orders    int64 `json:"orders"`
}

type NodeAuditIssue struct {
	OrderID    string `gorm:"primaryKey;type:char(36)" json:"order_id"`
	Reason     string `gorm:"primaryKey;size:48" json:"reason"`
	Evidence   string `json:"evidence"`
	DetectedAt int64  `json:"detected_at"`
	ResolvedAt int64  `gorm:"index;not null;default:0" json:"resolved_at"`
}

func migrateNodeFulfillmentAudit(tx *gorm.DB) error {
	if err := tx.AutoMigrate(&NodePackageGrant{}, &NodeAuditState{}, &NodeAuditIssue{}); err != nil {
		return err
	}
	now := time.Now().Unix()
	return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&NodeAuditState{ID: 1, EnabledAt: now, Through: now}).Error
}

func NodeFulfillmentSummary(db *gorm.DB) (NodeAuditState, int64, error) {
	var state NodeAuditState
	if err := db.First(&state, 1).Error; err != nil {
		return state, 0, err
	}
	var open int64
	if err := db.Model(&NodeAuditIssue{}).Where("resolved_at=0").Count(&open).Error; err != nil {
		return state, 0, err
	}
	return state, open, nil
}

func RunNodeFulfillmentAudit(db *gorm.DB, now int64) error {
	const day = 86400
	end := (now+8*3600)/day*day - 8*3600
	// A short grace period lets transactions spanning midnight finish.
	if now-end < 300 {
		return nil
	}
	err := db.Transaction(func(tx *gorm.DB) error {
		var state NodeAuditState
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&state, 1).Error; err != nil {
			return err
		}
		if state.Through >= end {
			return nil
		}
		state.FromAt, state.Through, state.CheckedAt, state.FailedAt, state.Orders = state.Through, end, now, 0, 0
		if err := auditNodeOrders(tx, &state); err != nil {
			return err
		}
		return tx.Save(&state).Error
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if err != nil {
		if writeErr := db.Model(&NodeAuditState{}).Where("id=1 AND through < ?", end).Update("failed_at", now).Error; writeErr != nil {
			return fmt.Errorf("audit: %w; recording failure: %v", err, writeErr)
		}
	}
	return err
}

func auditNodeOrders(tx *gorm.DB, state *NodeAuditState) error {
	// Include evidence written after the order, plus unresolved cases even when
	// a repair did not touch the order. Scan by primary key, not offset.
	const changed = `o.created_at >= @start OR (o.updated_at >= @start AND o.updated_at < @end)
 OR EXISTS (SELECT 1 FROM node_audit_issues i WHERE i.order_id=o.id AND i.resolved_at=0)
 OR EXISTS (SELECT 1 FROM node_package_grants g WHERE g.order_id=o.id AND g.created_at>=@start AND g.created_at<@end)
 OR EXISTS (SELECT 1 FROM user_balance_lots l WHERE l.source_type='topup_order' AND l.source_id=o.id
   AND ((l.created_at>=@start AND l.created_at<@end) OR (l.updated_at>=@start AND l.updated_at<@end)))
 OR EXISTS (SELECT 1 FROM user_balance_lot_transactions t WHERE t.source_type='topup_order' AND t.source_id=o.id AND t.tx_type='credit'
   AND ((t.created_at>=@start AND t.created_at<@end) OR (t.updated_at>=@start AND t.updated_at<@end)))
 OR EXISTS (SELECT 1 FROM node_refund_events r WHERE r.merchant_id=o.node_merchant_id AND r.trade_no=o.provider_order_id
   AND ((r.created_at>=@start AND r.created_at<@end) OR (r.updated_at>=@start AND r.updated_at<@end)))`
	const batch = 100
	last := ""
	for {
		var orders []TopupOrder
		err := tx.Table(TopupOrdersTableName+" AS o").
			Where("o.source=? AND o.provider_name=? AND o.created_at>=? AND o.created_at<? AND o.id>?", TopupOrderSourceTopUpAPI, nodePaymentProviderName, state.EnabledAt, state.Through, last).
			Where("("+changed+")", sql.Named("start", state.FromAt), sql.Named("end", state.Through)).
			Order("o.id").Limit(batch).Find(&orders).Error
		if err != nil {
			return err
		}
		if len(orders) == 0 {
			return nil
		}
		if err := auditNodeBatch(tx, orders, state.CheckedAt); err != nil {
			return err
		}
		state.Orders += int64(len(orders))
		if len(orders) < batch {
			return nil
		}
		last = orders[len(orders)-1].Id
	}
}

type nodeEvidence struct {
	lot     UserBalanceLot
	credits []UserBalanceLotTransaction
	grant   NodePackageGrant
	sub     UserPackageSubscription
	refunds []NodeRefundEvent
}

func auditNodeBatch(tx *gorm.DB, orders []TopupOrder, now int64) error {
	evidence := make(map[string]*nodeEvidence, len(orders))
	ids := make([]string, 0, len(orders))
	for i := range orders {
		normalizeTopupOrderRow(&orders[i])
		id := orders[i].Id
		ids = append(ids, id)
		evidence[id] = &nodeEvidence{}
	}
	var lots []UserBalanceLot
	var credits []UserBalanceLotTransaction
	var grants []NodePackageGrant
	var subs []UserPackageSubscription
	var refunds []struct {
		OrderID string
		NodeRefundEvent
	}
	if err := tx.Where("source_type=? AND source_id IN ?", UserBalanceLotSourceTopup, ids).Find(&lots).Error; err != nil {
		return err
	}
	for _, l := range lots {
		evidence[strings.TrimSpace(l.SourceID)].lot = l
	}
	if err := tx.Where("source_type=? AND source_id IN ? AND tx_type=?", UserBalanceLotSourceTopup, ids, UserBalanceLotTxTypeCredit).Find(&credits).Error; err != nil {
		return err
	}
	for _, c := range credits {
		e := evidence[strings.TrimSpace(c.SourceID)]
		e.credits = append(e.credits, c)
	}
	if err := tx.Where("order_id IN ?", ids).Find(&grants).Error; err != nil {
		return err
	}
	subIDs := make([]string, 0, len(grants))
	for _, g := range grants {
		subIDs = append(subIDs, g.SubscriptionID)
	}
	if len(subIDs) > 0 {
		if err := tx.Where("id IN ?", subIDs).Find(&subs).Error; err != nil {
			return err
		}
		bySub := map[string]UserPackageSubscription{}
		for _, s := range subs {
			bySub[strings.TrimSpace(s.Id)] = s
		}
		for _, g := range grants {
			e := evidence[strings.TrimSpace(g.OrderID)]
			e.grant, e.sub = g, bySub[strings.TrimSpace(g.SubscriptionID)]
		}
	}
	if err := tx.Table("node_refund_events AS r").Select("o.id AS order_id,r.*").
		Joins("JOIN topup_orders o ON o.node_merchant_id=r.merchant_id AND o.provider_order_id=r.trade_no").
		Where("o.id IN ?", ids).Scan(&refunds).Error; err != nil {
		return err
	}
	for _, r := range refunds {
		e := evidence[strings.TrimSpace(r.OrderID)]
		e.refunds = append(e.refunds, r.NodeRefundEvent)
	}
	var open []NodeAuditIssue
	if err := tx.Where("order_id IN ? AND resolved_at=0", ids).Find(&open).Error; err != nil {
		return err
	}
	type key struct{ id, reason string }
	issues := map[key]NodeAuditIssue{}
	for _, o := range orders {
		for reason, details := range evidence[o.Id].check(o) {
			issues[key{o.Id, reason}] = NodeAuditIssue{OrderID: o.Id, Reason: reason, Evidence: details, DetectedAt: now}
		}
	}
	for _, old := range open {
		k := key{strings.TrimSpace(old.OrderID), old.Reason}
		if updated, ok := issues[k]; ok {
			if updated.Evidence == old.Evidence {
				delete(issues, k)
			} else {
				updated.DetectedAt = old.DetectedAt
				issues[k] = updated
			}
		} else if err := tx.Model(&old).Update("resolved_at", now).Error; err != nil {
			return err
		}
	}
	for _, issue := range issues {
		if err := tx.Clauses(clause.OnConflict{UpdateAll: true}).Create(&issue).Error; err != nil {
			return err
		}
	}
	return nil
}

func (e *nodeEvidence) check(o TopupOrder) map[string]string {
	issues := map[string]string{}
	fulfilled := o.Status == TopupOrderStatusFulfilled
	if o.BusinessType == TopupOrderBusinessBalance && fulfilled {
		l := e.lot
		amount, err := o.DisplayCreditAmount()
		if err != nil || amount <= 0 || l.Id == "" || strings.TrimSpace(l.UserID) != o.UserID || strings.TrimSpace(l.GroupID) != o.GroupID || l.TotalAmount != amount || l.ExpiresAt != o.CreditExpiresAt {
			issues["balance_lot"] = fmt.Sprintf("YYC %d / %d", amount, l.TotalAmount)
		}
		if len(e.credits) != 1 {
			issues["credit_count"] = fmt.Sprintf("1 / %d", len(e.credits))
		} else {
			c := e.credits[0]
			delta, err := NormalizeYYCAmount(c.DeltaAmount, c.YYCVersion)
			if err != nil || strings.TrimSpace(c.UserID) != o.UserID || c.LotID != l.Id || delta != amount || c.LotRemainingBefore != 0 || c.LotRemainingAfter != c.DeltaAmount {
				issues["credit"] = fmt.Sprintf("YYC %d / %d", amount, delta)
			}
		}
	} else if e.lot.Id != "" || len(e.credits) > 0 {
		issues["unexpected_credit"] = o.Status
	}
	if o.BusinessType == TopupOrderBusinessPackage && fulfilled {
		g, s := e.grant, e.sub
		if g.OrderID == "" || g.UserID != o.UserID || g.GroupID != o.GroupID || g.PackageID != o.PackageID || g.Operation != o.OperationType ||
			s.Id == "" || strings.TrimSpace(s.UserID) != g.UserID || strings.TrimSpace(s.PackageID) != g.PackageID || strings.TrimSpace(s.GroupID) != g.GroupID ||
			g.StartedAt != s.StartedAt || (g.ExpiresAt > 0 && g.ExpiresAt <= g.StartedAt) || (s.ExpiresAt > 0 && s.ExpiresAt < g.ExpiresAt) ||
			(g.Operation == TopupOrderOperationRenew && g.ExpiresAt <= g.PreviousExpiresAt) {
			issues["package_grant"] = o.OperationType + " / " + strings.TrimSpace(g.SubscriptionID)
		}
	} else if e.grant.OrderID != "" {
		issues["unexpected_grant"] = o.Status
	}
	var total int64
	for _, r := range e.refunds {
		if r.Gateway != o.NodeGateway || r.State == "conflict" || r.Conflict != "" {
			issues["refund_conflict"] = r.RefundNo
			continue
		}
		if r.State != "verified" {
			continue
		}
		if r.AmountMinor <= 0 || r.AmountMinor > math.MaxInt64-total {
			issues["refund_amount"] = r.RefundNo
			continue
		}
		total += r.AmountMinor
	}
	if total > 0 || o.NodeRefundedMinor != 0 {
		raw, err := TopupOrderAmountMinor(o)
		paid, parseErr := strconv.ParseInt(raw, 10, 64)
		if err != nil || parseErr != nil || total != o.NodeRefundedMinor || total > paid {
			issues["refund_amount"] = fmt.Sprintf("%s %d / %d", o.Currency, o.NodeRefundedMinor, total)
		}
		if fulfilled {
			issues["refund_granted"] = fmt.Sprintf("%s %d", o.Currency, total)
		}
	}
	return issues
}
