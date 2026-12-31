package model

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/yeying-community/router/common/config"
	"github.com/yeying-community/router/common/logger"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const nodeRefundQueryPath = "/api/v1/public/payment/gateway/refunds/query"

// Node always sends eventId = "refund.succeeded:" + refundNo. Both identities
// are merchant-scoped. Keep the first signed evidence even on conflicting retries.
type NodeRefundEvent struct {
	MerchantID  string `gorm:"primaryKey;size:128"`
	RefundNo    string `gorm:"primaryKey;size:255"`
	EventID     string `gorm:"size:280;not null"`
	TradeNo     string `gorm:"size:255;not null;index"`
	AmountMinor int64
	RefundedAt  string
	Gateway     string
	State       string `gorm:"size:32;not null;index:idx_node_refund_due"`
	NextCheckAt int64  `gorm:"index:idx_node_refund_due"`
	Attempts    int
	Conflict    string
	CreatedAt   int64
	UpdatedAt   int64
}

func migrateNodePaymentChecks(tx *gorm.DB) error {
	for _, field := range []string{"NodeCheckUntil", "NodeNextCheckAt", "NodeCheckAttempts", "NodeRefundedMinor", "NodeRefundState"} {
		if !tx.Migrator().HasColumn(&TopupOrder{}, field) {
			if err := tx.Migrator().AddColumn(&TopupOrder{}, field); err != nil {
				return err
			}
		}
	}
	return tx.AutoMigrate(&NodeRefundEvent{})
}

// An unbound trade has no order row to lock yet. Serialize first binding and
// refund receipt for that trade, then lock the order before changing either.
func lockNodeTrade(tx *gorm.DB, merchant, trade string) error {
	if tx.Dialector.Name() == "postgres" {
		return tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?, 0))", "node-trade:"+merchant+":"+trade).Error
	}
	return nil
}

func lockRefundOrder(tx *gorm.DB, event NodeRefundEvent) (TopupOrder, error) {
	var order TopupOrder
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where(nodeProviderSQL).
		Where("source = ? AND node_merchant_id = ? AND provider_order_id = ?", TopupOrderSourceTopUpAPI, event.MerchantID, event.TradeNo).
		Take(&order).Error
	normalizeTopupOrderRow(&order)
	return order, err
}

func pauseNodeRefund(tx *gorm.DB, order TopupOrder, state string) error {
	return tx.Model(&TopupOrder{}).Where("id = ?", order.Id).UpdateColumns(map[string]any{
		"node_refund_state": state, "status_message": TopupErrorPaymentRefundReview, "redirect_url": "",
	}).Error
}

// RecordNodeRefundWithDB accepts only an authenticated event. Acknowledgment
// depends on the inbox transaction, never on the availability of the gateway.
func RecordNodeRefundWithDB(db *gorm.DB, event NodeRefundEvent) error {
	event.Gateway = nodeGateway()
	event.State = "pending"
	return db.Transaction(func(tx *gorm.DB) error {
		if err := lockNodeTrade(tx, event.MerchantID, event.TradeNo); err != nil {
			return err
		}
		order, err := lockRefundOrder(tx, event)
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		insert := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&event)
		if insert.Error != nil {
			return insert.Error
		}
		if insert.RowsAffected == 0 {
			var old NodeRefundEvent
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("merchant_id=? AND refund_no=?", event.MerchantID, event.RefundNo).Take(&old).Error; err != nil {
				return err
			}
			if old.TradeNo == event.TradeNo && old.AmountMinor == event.AmountMinor && old.RefundedAt == event.RefundedAt && old.Gateway == event.Gateway {
				return nil
			}
			logger.SysWarnf("[topup.node] conflicting refund event refund_no=%q", event.RefundNo)
			conflict := event.TradeNo + ":" + strconv.FormatInt(event.AmountMinor, 10) + ":" + event.RefundedAt
			if err := tx.Model(&old).Update("conflict", conflict).Error; err != nil {
				return err
			}
			if order.Id != "" {
				return pauseNodeRefund(tx, order, "refund_conflict")
			}
			return nil
		}
		if order.Id == "" {
			logger.SysWarnf("[topup.node] awaiting original order for refund_no=%q", event.RefundNo)
			return nil
		}
		if order.NodeRefundState == "refund_conflict" {
			return nil
		}
		return pauseNodeRefund(tx, order, "refund_verifying")
	})
}

func ReconcileNodeRefundsWithDB(db *gorm.DB, limit int) error {
	if config.EffectiveTopUpMode() != config.TopUpModeNode {
		return nil
	}
	var events []NodeRefundEvent
	err := db.Where("merchant_id=? AND gateway=? AND state='pending' AND next_check_at<=?", strings.TrimSpace(config.TopUpNodeMerchantID), nodeGateway(), time.Now().Unix()).
		Order("next_check_at, created_at, refund_no").Limit(limit).Find(&events).Error
	if err != nil {
		return err
	}
	var failures []error
	for _, e := range events {
		now := time.Now().Unix()
		next := now + max(nodeCheckDelay(e.Attempts), 2*int64(config.TopUpAPITimeoutSecondsValue())+5)
		claim := db.Model(&e).Where("state='pending' AND next_check_at<=?", now).
			Updates(map[string]any{"next_check_at": next, "attempts": e.Attempts + 1})
		if claim.Error != nil {
			failures = append(failures, claim.Error)
		} else if claim.RowsAffected == 1 {
			if err := verifyNodeRefund(db, e); err != nil {
				failures = append(failures, err)
			}
		}
	}
	return errors.Join(failures...)
}

func verifyNodeRefund(db *gorm.DB, event NodeRefundEvent) error {
	var refund struct {
		RefundNo, TradeNo, AmountMinor, Status string
	}
	if err := doNodePaymentRequest(nodeRefundQueryPath, map[string]any{"refundNo": event.RefundNo}, &refund, "query"); err != nil {
		return err
	}
	var trade nodePaymentQueryResponse
	if err := doNodePaymentRequest(nodePaymentQueryPath, map[string]any{"tradeNo": event.TradeNo}, &trade, "query"); err != nil {
		return err
	}
	return db.Transaction(func(tx *gorm.DB) error {
		if err := lockNodeTrade(tx, event.MerchantID, event.TradeNo); err != nil {
			return err
		}
		order, err := lockRefundOrder(tx, event)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			// A lost creation response may leave this order unbound. Only bind
			// it after verifying the gateway's original transaction.
			order, err = selectTopupOrderForCallbackWithDB(tx, trade.ExternalOrderID, "", "")
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil
			}
			if err == nil && (!isNodeTopupOrder(order) || order.Source != TopupOrderSourceTopUpAPI ||
				order.NodeMerchantID != event.MerchantID || !order.nodeMerchantMatches() || order.NodeRequest == "" ||
				order.ProviderOrderID != "" || trade.TradeNo != event.TradeNo || trade.validateOrder(order) != nil) {
				return nodeEvidenceError()
			}
			if err == nil {
				order.ProviderOrderID = trade.TradeNo
				if err := tx.Model(&order).UpdateColumn("provider_order_id", trade.TradeNo).Error; err != nil {
					return err
				}
			}
		}
		if err != nil {
			return err
		}
		var current NodeRefundEvent
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("merchant_id=? AND refund_no=?", event.MerchantID, event.RefundNo).Take(&current).Error; err != nil {
			return err
		}
		if current.State != "pending" {
			return nil
		}
		total, parseErr := strconv.ParseInt(trade.AmountMinor, 10, 64)
		if parseErr != nil || !order.nodeMerchantMatches() || trade.validateOrder(order) != nil ||
			(trade.Status != "refunded" && trade.Status != "partially_refunded" && trade.Status != "refund_pending") ||
			refund.RefundNo != event.RefundNo || refund.TradeNo != event.TradeNo || refund.Status != "succeeded" ||
			refund.AmountMinor != strconv.FormatInt(event.AmountMinor, 10) || event.AmountMinor <= 0 || event.AmountMinor > total-order.NodeRefundedMinor {
			logger.SysWarnf("[topup.node] refund evidence conflict order_id=%s", order.Id)
			if err := tx.Model(&current).Update("state", "conflict").Error; err != nil {
				return err
			}
			return pauseNodeRefund(tx, order, "refund_conflict")
		}
		if err := tx.Model(&current).Update("state", "verified").Error; err != nil {
			return err
		}
		order.NodeRefundedMinor += event.AmountMinor
		state := "refund_partial"
		if order.NodeRefundedMinor == total {
			state = "refund_full"
		}
		if current.Conflict != "" || order.NodeRefundState == "refund_conflict" {
			state = "refund_conflict"
		}
		if err := tx.Model(&order).UpdateColumn("node_refunded_minor", order.NodeRefundedMinor).Error; err != nil {
			return err
		}
		logger.SysWarnf("[topup.node] refund requires review order_id=%s status=%s state=%s", order.Id, order.Status, state)
		return pauseNodeRefund(tx, order, state)
	})
}
