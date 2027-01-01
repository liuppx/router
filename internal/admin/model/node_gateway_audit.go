package model

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/yeying-community/router/common/config"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	nodeMerchantAuditTransaction = "transaction"
	nodeMerchantAuditRefund      = "refund"
	nodeMerchantAuditOverlap     = int64(5 * 60)
	nodeMerchantAuditInitialScan = int64(7 * 24 * 60 * 60)
)

type NodeMerchantRecord struct {
	MerchantID      string `gorm:"primaryKey;size:128" json:"merchant_id"`
	ResourceType    string `gorm:"primaryKey;size:16" json:"resource_type"`
	RecordID        string `gorm:"primaryKey;size:255" json:"record_id"`
	TradeNo         string `gorm:"size:255;index" json:"trade_no"`
	ExternalOrderID string `gorm:"size:128;index" json:"external_order_id"`
	AmountMinor     string `gorm:"size:32" json:"amount_minor"`
	Currency        string `gorm:"size:3" json:"currency"`
	Status          string `gorm:"size:32" json:"status"`
	Channel         string `gorm:"size:32" json:"channel"`
	ChannelRecordID string `gorm:"size:255" json:"channel_record_id"`
	CreatedAt       string `gorm:"size:64" json:"created_at"`
	PaidAt          string `gorm:"size:64" json:"paid_at"`
	UpdatedAt       string `gorm:"size:64;index" json:"updated_at"`
}

type NodeGatewayAuditCheckpoint struct {
	ID        string `gorm:"primaryKey;size:16" json:"id"`
	EnabledAt int64  `json:"enabled_at"`
	Through   int64  `json:"through"`
	CheckedAt int64  `json:"checked_at"`
	FailedAt  int64  `json:"failed_at"`
	Records   int64  `json:"records"`
}

type NodeMerchantAuditIssue struct {
	MerchantID   string `gorm:"primaryKey;size:128" json:"merchant_id"`
	ResourceType string `gorm:"primaryKey;size:16" json:"resource_type"`
	RecordID     string `gorm:"primaryKey;size:255" json:"record_id"`
	Reason       string `gorm:"primaryKey;size:48" json:"reason"`
	OrderID      string `gorm:"size:128;index" json:"order_id"`
	Evidence     string `json:"evidence"`
	DetectedAt   int64  `json:"detected_at"`
	ResolvedAt   int64  `gorm:"index;not null;default:0" json:"resolved_at"`
}

type NodeGatewayPage struct {
	Items        []NodeGatewayRecord `json:"items"`
	NextCursor   string              `json:"nextCursor"`
	HasMore      bool                `json:"hasMore"`
	ChangedUntil string              `json:"changedUntil"`
}

type NodeGatewayRecord struct {
	TradeNo         string `json:"tradeNo"`
	RefundNo        string `json:"refundNo"`
	ExternalOrderID string `json:"externalOrderId"`
	AmountMinor     string `json:"amountMinor"`
	Currency        string `json:"currency"`
	Status          string `json:"status"`
	Channel         string `json:"channel"`
	ChannelTradeNo  string `json:"channelTradeNo"`
	ChannelRefundNo string `json:"channelRefundNo"`
	CreatedAt       string `json:"createdAt"`
	PaidAt          string `json:"paidAt"`
	UpdatedAt       string `json:"updatedAt"`
}

type NodeAuditIssueView struct {
	MerchantID   string `json:"merchant_id"`
	ResourceType string `json:"resource_type"`
	RecordID     string `json:"record_id"`
	OrderID      string `json:"order_id"`
	Reason       string `json:"reason"`
	Evidence     string `json:"evidence"`
	DetectedAt   int64  `json:"detected_at"`
	ResolvedAt   int64  `json:"resolved_at"`
}

func migrateNodeGatewayAudit(tx *gorm.DB) error {
	if err := tx.AutoMigrate(&NodeMerchantRecord{}, &NodeGatewayAuditCheckpoint{}, &NodeMerchantAuditIssue{}); err != nil {
		return err
	}
	now := time.Now().Unix()
	start := now - nodeMerchantAuditInitialScan
	for _, kind := range []string{nodeMerchantAuditTransaction, nodeMerchantAuditRefund} {
		row := NodeGatewayAuditCheckpoint{ID: kind, EnabledAt: start, Through: start}
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&row).Error; err != nil {
			return err
		}
	}
	return nil
}

func NodeGatewayAuditSummary(db *gorm.DB) ([]NodeGatewayAuditCheckpoint, int64, error) {
	var checkpoints []NodeGatewayAuditCheckpoint
	if err := db.Order("id").Find(&checkpoints).Error; err != nil {
		return nil, 0, err
	}
	var open int64
	err := db.Model(&NodeMerchantAuditIssue{}).Where("resolved_at=0").Count(&open).Error
	return checkpoints, open, err
}

func ListNodeAuditIssueViews(db *gorm.DB, resolved bool, page, pageSize int) ([]NodeAuditIssueView, int64, error) {
	status := "resolved_at=0"
	if resolved {
		status = "resolved_at>0"
	}
	var total int64
	query := `SELECT order_id AS "order_id", '' AS "merchant_id", 'router_order' AS "resource_type",
  order_id AS "record_id", reason, evidence, detected_at, resolved_at FROM node_audit_issues WHERE ` + status + `
UNION ALL
SELECT order_id AS "order_id", merchant_id AS "merchant_id", resource_type, record_id, reason, evidence, detected_at, resolved_at
  FROM node_merchant_audit_issues WHERE ` + status
	countSQL := `SELECT COUNT(*) FROM (` + query + `) audit_rows`
	if err := db.Raw(countSQL).Scan(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []NodeAuditIssueView
	listSQL := `SELECT * FROM (` + query + `) audit_rows ORDER BY resolved_at DESC, detected_at DESC, resource_type, record_id, reason LIMIT ? OFFSET ?`
	if err := db.Raw(listSQL, pageSize, (page-1)*pageSize).Scan(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

func RunNodeGatewayAudit(db *gorm.DB, now int64) error {
	if config.EffectiveTopUpMode() != config.TopUpModeNode {
		return nil
	}
	if _, err := nodePaymentURL(nodePaymentTransactionsListPath); err != nil {
		return err
	}
	var failures []error
	for _, kind := range []string{nodeMerchantAuditTransaction, nodeMerchantAuditRefund} {
		if err := scanNodeGatewayResource(db, kind, now); err != nil {
			failures = append(failures, fmt.Errorf("%s scan: %w", kind, err))
		}
	}
	return errors.Join(failures...)
}

func scanNodeGatewayResource(db *gorm.DB, kind string, now int64) error {
	var checkpoint NodeGatewayAuditCheckpoint
	if err := db.First(&checkpoint, "id = ?", kind).Error; err != nil {
		return err
	}
	end := now - nodeMerchantAuditOverlap
	if end <= checkpoint.Through {
		return nil
	}
	start := checkpoint.Through - nodeMerchantAuditOverlap
	if start < checkpoint.EnabledAt {
		start = checkpoint.EnabledAt
	}
	if end-start > 7*24*60*60 {
		end = start + 7*24*60*60
	}
	changedFrom := time.Unix(start, 0).UTC().Format("2006-01-02T15:04:05.000Z")
	changedUntil := time.Unix(end, 0).UTC().Format("2006-01-02T15:04:05.000Z")
	cursor := ""
	var count int64
	for pageNumber := 0; pageNumber < 10000; pageNumber++ {
		body := map[string]any{"changedFrom": changedFrom, "changedUntil": changedUntil, "limit": 100}
		if cursor != "" {
			body["cursor"] = cursor
		}
		var page NodeGatewayPage
		path := nodePaymentTransactionsListPath
		if kind == nodeMerchantAuditRefund {
			path = nodePaymentRefundsListPath
		}
		if err := doNodePaymentRequest(path, body, &page, "query"); err != nil {
			if recordErr := db.Model(&NodeGatewayAuditCheckpoint{}).Where("id=?", kind).Update("failed_at", now).Error; recordErr != nil {
				return fmt.Errorf("%w (recording failure: %v)", err, recordErr)
			}
			return err
		}
		if page.ChangedUntil != changedUntil {
			return markNodeGatewayAuditFailure(db, kind, now, fmt.Errorf("Node changedUntil does not match request"))
		}
		if len(page.Items) > 100 || (page.HasMore && strings.TrimSpace(page.NextCursor) == "") {
			return markNodeGatewayAuditFailure(db, kind, now, fmt.Errorf("Node returned an invalid page"))
		}
		if err := saveNodeGatewayPage(db, kind, page.Items, changedFrom, changedUntil, now); err != nil {
			return markNodeGatewayAuditFailure(db, kind, now, err)
		}
		count += int64(len(page.Items))
		if !page.HasMore {
			if kind == nodeMerchantAuditTransaction {
				if err := auditRouterTransactions(db, start, end, now); err != nil {
					return markNodeGatewayAuditFailure(db, kind, now, err)
				}
			} else if err := auditRouterRefunds(db, start, end, now); err != nil {
				return markNodeGatewayAuditFailure(db, kind, now, err)
			}
			return db.Model(&NodeGatewayAuditCheckpoint{}).Where("id=?", kind).Updates(map[string]any{
				"through": end, "checked_at": now, "failed_at": 0, "records": count,
			}).Error
		}
		next := strings.TrimSpace(page.NextCursor)
		if next == "" || next == cursor {
			return markNodeGatewayAuditFailure(db, kind, now, fmt.Errorf("Node cursor did not advance"))
		}
		cursor = next
	}
	return markNodeGatewayAuditFailure(db, kind, now, fmt.Errorf("Node page limit exceeded"))
}

func markNodeGatewayAuditFailure(db *gorm.DB, kind string, now int64, cause error) error {
	if err := db.Model(&NodeGatewayAuditCheckpoint{}).Where("id=?", kind).Update("failed_at", now).Error; err != nil {
		return fmt.Errorf("%w (recording failure: %v)", cause, err)
	}
	return cause
}

func saveNodeGatewayPage(db *gorm.DB, kind string, rows []NodeGatewayRecord, changedFrom, changedUntil string, now int64) error {
	merchant := strings.TrimSpace(config.TopUpNodeMerchantID)
	from, fromErr := time.Parse(time.RFC3339Nano, changedFrom)
	until, untilErr := time.Parse(time.RFC3339Nano, changedUntil)
	if fromErr != nil || untilErr != nil || !from.Before(until) {
		return fmt.Errorf("Router audit window is invalid")
	}
	lastUpdated := time.Time{}
	return db.Transaction(func(tx *gorm.DB) error {
		for _, row := range rows {
			recordID := strings.TrimSpace(row.TradeNo)
			if kind == nodeMerchantAuditRefund {
				recordID = strings.TrimSpace(row.RefundNo)
			}
			updated := strings.TrimSpace(row.UpdatedAt)
			amountText := strings.TrimSpace(row.AmountMinor)
			amount, amountErr := strconv.ParseInt(amountText, 10, 64)
			if recordID == "" || updated == "" || amountErr != nil || amount <= 0 || strings.TrimSpace(row.Status) == "" {
				return fmt.Errorf("Node returned an incomplete %s record", kind)
			}
			if amountText != strconv.FormatInt(amount, 10) {
				return fmt.Errorf("Node returned a noncanonical amount for %s", recordID)
			}
			updatedAt, err := time.Parse(time.RFC3339Nano, updated)
			if err != nil {
				return fmt.Errorf("Node returned an invalid updatedAt for %s", recordID)
			}
			if updatedAt.Before(from) || !updatedAt.Before(until) || (!lastUpdated.IsZero() && updatedAt.Before(lastUpdated)) {
				return fmt.Errorf("Node returned an out-of-window or unsorted updatedAt for %s", recordID)
			}
			if kind == nodeMerchantAuditTransaction && (strings.TrimSpace(row.ExternalOrderID) == "" || strings.TrimSpace(row.Currency) == "") {
				return fmt.Errorf("Node returned an incomplete transaction binding for %s", recordID)
			}
			if kind == nodeMerchantAuditRefund && strings.TrimSpace(row.TradeNo) == "" {
				return fmt.Errorf("Node returned an unbound refund %s", recordID)
			}
			lastUpdated = updatedAt
			record := NodeMerchantRecord{
				MerchantID: merchant, ResourceType: kind, RecordID: recordID, TradeNo: strings.TrimSpace(row.TradeNo),
				ExternalOrderID: strings.TrimSpace(row.ExternalOrderID), AmountMinor: strings.TrimSpace(row.AmountMinor),
				Currency: strings.ToUpper(strings.TrimSpace(row.Currency)), Status: strings.TrimSpace(row.Status),
				Channel: strings.TrimSpace(row.Channel), ChannelRecordID: strings.TrimSpace(row.ChannelTradeNo),
				CreatedAt: strings.TrimSpace(row.CreatedAt), PaidAt: strings.TrimSpace(row.PaidAt), UpdatedAt: updated,
			}
			if kind == nodeMerchantAuditRefund {
				record.TradeNo = strings.TrimSpace(row.TradeNo)
				record.ChannelRecordID = strings.TrimSpace(row.ChannelRefundNo)
			}
			if err := tx.Clauses(clause.OnConflict{UpdateAll: true}).Create(&record).Error; err != nil {
				return err
			}
			if err := auditNodeMerchantRecord(tx, record, now); err != nil {
				return err
			}
		}
		return nil
	})
}

func auditNodeMerchantRecord(tx *gorm.DB, row NodeMerchantRecord, now int64) error {
	reasons := map[string]string{}
	orderID := row.ExternalOrderID
	if row.ResourceType == nodeMerchantAuditTransaction {
		var order TopupOrder
		err := tx.Where("id=?", row.ExternalOrderID).Take(&order).Error
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				orderID = ""
				reasons["node_only_transaction"] = "Node transaction has no matching Router order"
			} else {
				return err
			}
		} else {
			normalizeTopupOrderRow(&order)
			orderID = strings.TrimSpace(order.Id)
			if !isNodeTopupOrder(order) || !order.nodeMerchantMatches() {
				reasons["transaction_binding"] = "Router order is not bound to this Node merchant"
			}
			if order.ProviderOrderID != "" && strings.TrimSpace(order.ProviderOrderID) != row.RecordID {
				reasons["transaction_number"] = fmt.Sprintf("Router %s / Node %s", strings.TrimSpace(order.ProviderOrderID), row.RecordID)
			}
			expected, amountErr := TopupOrderAmountMinor(order)
			if amountErr != nil || expected != row.AmountMinor || !strings.EqualFold(strings.TrimSpace(order.Currency), row.Currency) {
				reasons["transaction_amount"] = fmt.Sprintf("Router %s %s / Node %s %s", strings.TrimSpace(order.Currency), expected, row.Currency, row.AmountMinor)
			}
			statusMatches := false
			switch row.Status {
			case "created", "creating", "pending":
				statusMatches = order.Status == TopupOrderStatusCreated || order.Status == TopupOrderStatusPending
			case "paid":
				statusMatches = order.Status == TopupOrderStatusPaid || order.Status == TopupOrderStatusFulfilled
			case "refund_pending", "partially_refunded", "refunded":
				statusMatches = (order.Status == TopupOrderStatusPaid || order.Status == TopupOrderStatusFulfilled) && (order.NodeRefundedMinor > 0 || order.NodeRefundState != "")
			case "cancelled", "canceled":
				statusMatches = order.Status == TopupOrderStatusCanceled
			case "failed":
				statusMatches = order.Status == TopupOrderStatusFailed
			}
			if !statusMatches {
				reasons["transaction_status"] = fmt.Sprintf("Router %s / Node %s", order.Status, row.Status)
			}
		}
	} else {
		var event NodeRefundEvent
		err := tx.Where("merchant_id=? AND refund_no=?", row.MerchantID, row.RecordID).Take(&event).Error
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				if row.Status == "succeeded" {
					reasons["node_refund_without_router_event"] = "Node succeeded refund has no Router signed refund event"
				}
			} else {
				return err
			}
		} else {
			if event.TradeNo != row.TradeNo {
				reasons["refund_trade_number"] = fmt.Sprintf("Router %s / Node %s", event.TradeNo, row.TradeNo)
			}
			if fmt.Sprintf("%d", event.AmountMinor) != row.AmountMinor {
				reasons["refund_amount"] = fmt.Sprintf("Router %d / Node %s", event.AmountMinor, row.AmountMinor)
			}
			refundStatusMatches := (row.Status == "succeeded" && event.State == "verified") ||
				((row.Status == "pending" || row.Status == "processing") && event.State == "pending")
			if !refundStatusMatches {
				reasons["refund_status"] = fmt.Sprintf("Router %s / Node %s", event.State, row.Status)
			}
			var order TopupOrder
			if err := tx.Where("node_merchant_id=? AND provider_order_id=?", row.MerchantID, row.TradeNo).Take(&order).Error; err == nil {
				orderID = strings.TrimSpace(order.Id)
			} else if !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
		}
	}
	return reconcileNodeMerchantAuditIssues(tx, row, orderID, reasons, now)
}

func reconcileNodeMerchantAuditIssues(tx *gorm.DB, row NodeMerchantRecord, orderID string, reasons map[string]string, now int64) error {
	var open []NodeMerchantAuditIssue
	if err := tx.Where("merchant_id=? AND resource_type=? AND record_id=? AND resolved_at=0", row.MerchantID, row.ResourceType, row.RecordID).Find(&open).Error; err != nil {
		return err
	}
	for _, old := range open {
		if _, exists := reasons[old.Reason]; !exists {
			if err := tx.Model(&old).Update("resolved_at", now).Error; err != nil {
				return err
			}
		}
	}
	for reason, evidence := range reasons {
		var old NodeMerchantAuditIssue
		err := tx.Where("merchant_id=? AND resource_type=? AND record_id=? AND reason=?", row.MerchantID, row.ResourceType, row.RecordID, reason).Take(&old).Error
		if err == nil && old.ResolvedAt == 0 {
			if old.Evidence != evidence || old.OrderID != orderID {
				if err := tx.Model(&old).Updates(map[string]any{"evidence": evidence, "order_id": orderID}).Error; err != nil {
					return err
				}
			}
			continue
		}
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if err == nil {
			if err := tx.Model(&old).Updates(map[string]any{"order_id": orderID, "evidence": evidence, "detected_at": now, "resolved_at": 0}).Error; err != nil {
				return err
			}
			continue
		}
		issue := NodeMerchantAuditIssue{MerchantID: row.MerchantID, ResourceType: row.ResourceType, RecordID: row.RecordID, Reason: reason,
			OrderID: orderID, Evidence: evidence, DetectedAt: now}
		if err := tx.Create(&issue).Error; err != nil {
			return err
		}
	}
	return nil
}

func auditRouterTransactions(db *gorm.DB, start, end, now int64) error {
	var orders []TopupOrder
	if err := db.Where("source=? AND provider_name=? AND node_merchant_id=? AND provider_order_id<>'' AND (created_at>=? OR updated_at>=?) AND created_at<? AND updated_at<?",
		TopupOrderSourceTopUpAPI, nodePaymentProviderName, strings.TrimSpace(config.TopUpNodeMerchantID), start, start, end, end).Find(&orders).Error; err != nil {
		return err
	}
	for _, order := range orders {
		var record NodeMerchantRecord
		err := db.Where("merchant_id=? AND resource_type=? AND record_id=?", strings.TrimSpace(config.TopUpNodeMerchantID), nodeMerchantAuditTransaction, strings.TrimSpace(order.ProviderOrderID)).Take(&record).Error
		if err == nil {
			if err := auditNodeMerchantRecord(db, record, now); err != nil {
				return err
			}
			continue
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		row := NodeMerchantRecord{MerchantID: strings.TrimSpace(config.TopUpNodeMerchantID), ResourceType: nodeMerchantAuditTransaction,
			RecordID: strings.TrimSpace(order.ProviderOrderID), ExternalOrderID: strings.TrimSpace(order.Id), UpdatedAt: time.Unix(end, 0).UTC().Format(time.RFC3339Nano)}
		if err := reconcileNodeMerchantAuditIssues(db, row, strings.TrimSpace(order.Id), map[string]string{
			"router_transaction_missing_node": "Router has a bound trade number absent from the completed Node merchant scan",
		}, now); err != nil {
			return err
		}
	}
	return nil
}

func auditRouterRefunds(db *gorm.DB, start, end, now int64) error {
	var events []NodeRefundEvent
	if err := db.Where("merchant_id=? AND (created_at>=? OR updated_at>=?) AND created_at<? AND updated_at<?", strings.TrimSpace(config.TopUpNodeMerchantID), start, start, end, end).Find(&events).Error; err != nil {
		return err
	}
	for _, event := range events {
		var record NodeMerchantRecord
		err := db.Where("merchant_id=? AND resource_type=? AND record_id=?", event.MerchantID, nodeMerchantAuditRefund, event.RefundNo).Take(&record).Error
		if err == nil {
			if err := auditNodeMerchantRecord(db, record, now); err != nil {
				return err
			}
			continue
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		row := NodeMerchantRecord{MerchantID: event.MerchantID, ResourceType: nodeMerchantAuditRefund, RecordID: event.RefundNo, TradeNo: event.TradeNo,
			UpdatedAt: time.Unix(end, 0).UTC().Format(time.RFC3339Nano)}
		if err := reconcileNodeMerchantAuditIssues(db, row, "", map[string]string{
			"router_refund_missing_node": "Router has a signed refund event absent from the completed Node merchant scan",
		}, now); err != nil {
			return err
		}
	}
	return nil
}
