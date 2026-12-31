package model

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/yeying-community/router/common/config"
	"github.com/yeying-community/router/common/logger"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const nodeReview = "payment_evidence_review"

func migrateNodeOrderRecovery(tx *gorm.DB) error {
	m := tx.Migrator()
	for _, field := range []string{"NodeMerchantID", "NodeGateway", "NodeRequest", "NodeIntent", "NodeCreateUntil", "NodeCancelRequested", "NodeExpiresAt", "NodeUpstreamID"} {
		if !m.HasColumn(&TopupOrder{}, field) {
			if err := m.AddColumn(&TopupOrder{}, field); err != nil {
				return err
			}
		}
	}
	for _, index := range []string{"uidx_topup_node_trade", "uidx_topup_node_intent"} {
		if !m.HasIndex(&TopupOrder{}, index) {
			if err := m.CreateIndex(&TopupOrder{}, index); err != nil {
				return err
			}
		}
	}
	return nil
}

func nodeEvidenceError() error {
	return NewTopupFlowError(TopupErrorPaymentResponseInvalid, "支付信息不一致，订单待核查", nil)
}

func nodeRefundBlocked(o TopupOrder) bool {
	return o.NodeRefundState != "" || o.StatusMessage == TopupErrorPaymentRefundPending || o.StatusMessage == TopupErrorPaymentRefundReview
}

func nodeRefundError(o TopupOrder) error {
	return NewTopupFlowError(o.StatusMessage, "订单涉及退款，暂停履约", nil)
}

func validNodeCheckoutURL(link string) bool {
	u, err := url.Parse(link)
	return err == nil && u.User == nil && u.Hostname() != "" && (u.Scheme == "https" || u.Scheme == "weixin")
}

func nodeGateway() string {
	return strings.TrimRight(strings.TrimSpace(config.TopUpNodeURL), "/")
}

func (o TopupOrder) nodeMerchantMatches() bool {
	if o.NodeMerchantID == "" {
		return o.NodeRequest == ""
	}
	return o.NodeMerchantID == strings.TrimSpace(config.TopUpNodeMerchantID) && o.NodeGateway == nodeGateway()
}

// Never expose a stale payment link, even when an order is read without refreshing it.
func (o TopupOrder) PaymentLink() string {
	if isNodeTopupOrder(o) && (o.Status != TopupOrderStatusPending || !o.nodeMerchantMatches() ||
		o.NodeCancelRequested || o.StatusMessage == nodeReview || nodeRefundBlocked(o) ||
		isExpiredNodeTopupOrder(o, time.Now().Unix())) {
		return ""
	}
	return o.RedirectURL
}

func createOrResumeNodeOrder(db *gorm.DB, o TopupOrder) (TopupOrder, error) {
	if _, err := nodePaymentURL(nodePaymentCreatePath); err != nil {
		return TopupOrder{}, err
	}
	body, err := buildNodePaymentCreateBody(o, o.ClientType)
	if err != nil {
		return TopupOrder{}, err
	}
	snapshot, err := json.Marshal(body)
	if err != nil {
		return TopupOrder{}, err
	}
	o.NodeRequest = string(snapshot)
	o.NodeMerchantID = strings.TrimSpace(config.TopUpNodeMerchantID)
	o.NodeGateway = nodeGateway()
	// Release the key only on confirmed closure, failure or successful fulfillment.
	product := o.TopupPlanID
	if o.BusinessType == TopupOrderBusinessPackage {
		product = o.PackageID
	}
	o.NodeIntent = fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join([]string{o.UserID, o.BusinessType, product, o.OperationType}, "\x00"))))
	for attempt := 0; attempt < 2; attempt++ {
		inserted := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&o)
		if inserted.Error != nil {
			return TopupOrder{}, inserted.Error
		}
		if inserted.RowsAffected == 1 {
			return sendNodeCreation(db, o, true)
		}
		var current TopupOrder
		if err := db.Where("node_intent = ? AND user_id = ?", o.NodeIntent, o.UserID).Take(&current).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				continue
			}
			return TopupOrder{}, err
		}
		normalizeTopupOrderRow(&current)
		if !current.nodeMerchantMatches() || current.StatusMessage == nodeReview {
			return markNodeReview(db, current)
		}
		if current.Status == TopupOrderStatusPaid || current.NodeCancelRequested {
			return refreshNodeOrder(db, current)
		}
		if isExpiredNodeTopupOrder(current, time.Now().Unix()) {
			closed, err := requestNodeCancellation(db, current)
			if err != nil || (closed.Status != TopupOrderStatusCanceled && closed.Status != TopupOrderStatusFailed) {
				return closed, err
			}
			continue
		}
		// Return the original checkout even if product pricing or the client changed.
		if current.ProviderOrderID == "" {
			return refreshNodeOrder(db, current)
		}
		return current, nil
	}
	return TopupOrder{}, nodeEvidenceError()
}

func sendNodeCreation(db *gorm.DB, o TopupOrder, first bool) (TopupOrder, error) {
	now := time.Now().Unix()
	if o.NodeCancelRequested || isExpiredNodeTopupOrder(o, now) || o.NodeRequest == "" || o.Status != TopupOrderStatusCreated {
		return o, nil
	}
	var body map[string]any
	minor, err := TopupOrderAmountMinor(o)
	if !o.nodeMerchantMatches() || err != nil || json.Unmarshal([]byte(o.NodeRequest), &body) != nil ||
		body["idempotencyKey"] != o.TransactionID || body["externalOrderId"] != o.Id || body["amountMinor"] != minor || body["currency"] != o.Currency {
		return markNodeReview(db, o)
	}
	// Claim briefly before network I/O. A crashed worker cannot strand this order.
	until := now + int64(config.TopUpAPITimeoutSecondsValue()) + 5
	claim := db.Model(&TopupOrder{}).Where("id = ? AND status = ? AND provider_order_id = '' AND NOT node_cancel_requested AND node_create_until <= ? AND status_message = ?", o.Id, TopupOrderStatusCreated, now, o.StatusMessage).
		Updates(map[string]any{"node_create_until": until, "last_query_at": now})
	if claim.Error != nil {
		return TopupOrder{}, claim.Error
	}
	if claim.RowsAffected == 0 {
		return GetTopupOrderByIDWithDB(db, o.Id, o.UserID)
	}
	var result nodePaymentQueryResponse
	if err := doNodePaymentRequest(nodePaymentCreatePath, body, &result, "create"); err != nil {
		if TopupErrorCode(err) == nodeReview {
			return markNodeReview(db, o)
		}
		updates := map[string]any{"node_create_until": 0, "query_failed": true}
		rejected := first && TopupErrorCode(err) == TopupErrorPaymentRequestBuildFailed
		if rejected {
			updates["status"] = TopupOrderStatusFailed
			updates["node_intent"] = ""
			updates["status_message"] = TopupErrorCode(err)
		}
		saved := db.Model(&TopupOrder{}).Where("id = ? AND node_create_until = ? AND provider_order_id = '' AND status = ?", o.Id, until, TopupOrderStatusCreated).Updates(updates)
		if saved.Error != nil {
			return TopupOrder{}, saved.Error
		}
		if rejected && saved.RowsAffected == 1 {
			return TopupOrder{}, err
		}
		// A lost response says nothing about payment. Preserve the local checkout.
		return GetTopupOrderByIDWithDB(db, o.Id, o.UserID)
	}
	updated, _, err := applyNodeResult(db, o, result, nodePaymentCreatePath, "")
	return updated, err
}

func markNodeReview(db *gorm.DB, o TopupOrder) (TopupOrder, error) {
	logger.SysWarnf("[topup.node] payment evidence needs review order_id=%s", o.Id)
	err := db.Model(&TopupOrder{}).Where("id = ? AND status IN ? AND status_message NOT IN ?", o.Id, []string{"created", "pending", "paid"}, []string{TopupErrorPaymentRefundPending, TopupErrorPaymentRefundReview}).
		Updates(map[string]any{"status_message": nodeReview, "redirect_url": "", "node_create_until": 0}).Error
	if err != nil {
		return TopupOrder{}, err
	}
	return TopupOrder{}, nodeEvidenceError()
}

func refreshNodeOrder(db *gorm.DB, o TopupOrder) (TopupOrder, error) {
	if o.StatusMessage == nodeReview {
		return TopupOrder{}, nodeEvidenceError()
	}
	if !o.nodeMerchantMatches() {
		return markNodeReview(db, o)
	}
	if o.StatusMessage == TopupErrorPaymentRefundReview {
		return TopupOrder{}, nodeRefundError(o)
	}
	if o.ProviderOrderID == "" {
		return sendNodeCreation(db, o, false)
	}
	updated, _, err := queryNodeTrade(db, o, o.ProviderOrderID, nodePaymentQueryPath, "")
	if err != nil {
		return TopupOrder{}, err
	}
	if updated.NodeCancelRequested && (updated.Status == TopupOrderStatusCreated || updated.Status == TopupOrderStatusPending) {
		updated, _, err = queryNodeTrade(db, updated, updated.ProviderOrderID, nodePaymentCancelPath, "")
	}
	return updated, err
}

func requestNodeCancellation(db *gorm.DB, o TopupOrder) (TopupOrder, error) {
	if o.Status == TopupOrderStatusCanceled {
		return o, nil
	}
	if o.Status != TopupOrderStatusCreated && o.Status != TopupOrderStatusPending {
		return TopupOrder{}, fmt.Errorf("订单已支付或已关闭，无法取消")
	}
	if o.StatusMessage == nodeReview || nodeRefundBlocked(o) {
		return TopupOrder{}, nodeEvidenceError()
	}
	saved := db.Model(&TopupOrder{}).Where("id = ? AND status IN ?", o.Id, []string{"created", "pending"}).
		Updates(map[string]any{"node_cancel_requested": true, "redirect_url": ""})
	if saved.Error != nil {
		return TopupOrder{}, saved.Error
	}
	current, err := GetTopupOrderByIDWithDB(db, o.Id, o.UserID)
	if err != nil || saved.RowsAffected == 0 || current.ProviderOrderID == "" {
		return current, err
	}
	return refreshNodeOrder(db, current)
}

func queryNodeTrade(db *gorm.DB, o TopupOrder, trade, path, upstreamID string) (TopupOrder, bool, error) {
	if !o.nodeMerchantMatches() {
		_, err := markNodeReview(db, o)
		return TopupOrder{}, false, err
	}
	op := "query"
	if path == nodePaymentCancelPath {
		op = "cancel"
	}
	var result nodePaymentQueryResponse
	err := doNodePaymentRequest(path, map[string]any{"tradeNo": trade}, &result, op)
	if err != nil {
		if saveErr := db.Model(&TopupOrder{}).Where("id = ? AND status = ?", o.Id, o.Status).
			Updates(map[string]any{"last_query_at": time.Now().Unix(), "query_failed": true}).Error; saveErr != nil {
			return TopupOrder{}, false, saveErr
		}
		return TopupOrder{}, false, err
	}
	if result.TradeNo != trade {
		_, err := markNodeReview(db, o)
		return TopupOrder{}, false, err
	}
	return applyNodeResult(db, o, result, path, upstreamID)
}

// ConfirmNodePaymentWithDB is called only after the controller has verified the signed payment event.
func ConfirmNodePaymentWithDB(db *gorm.DB, o TopupOrder, trade, paidAt, upstreamID string) (TopupOrder, bool, error) {
	normalizeTopupOrderRow(&o)
	if o.ProviderOrderID != "" && o.ProviderOrderID != trade {
		_, err := markNodeReview(db, o)
		return TopupOrder{}, false, err
	}
	if o.ProviderOrderID == "" && o.NodeRequest == "" {
		return TopupOrder{}, false, nodeEvidenceError()
	}
	if o.ProviderOrderID == "" || o.StatusMessage == TopupErrorPaymentRefundPending {
		return queryNodeTrade(db, o, trade, nodePaymentQueryPath, upstreamID)
	}
	minor, err := TopupOrderAmountMinor(o)
	if err != nil {
		return TopupOrder{}, false, err
	}
	result := nodePaymentQueryResponse{MerchantID: strings.TrimSpace(config.TopUpNodeMerchantID), ExternalOrderID: o.Id, TradeNo: trade,
		AmountMinor: minor, Currency: o.Currency, Status: "paid", PaidAt: paidAt}
	return applyNodeResult(db, o, result, "webhook", upstreamID)
}

// Apply every source of Node evidence under the same row lock. Network I/O
// has finished before this transaction. Fulfillment has its own idempotent lock.
func applyNodeResult(db *gorm.DB, original TopupOrder, r nodePaymentQueryResponse, path, upstreamID string) (TopupOrder, bool, error) {
	var current TopupOrder
	var outcome error
	err := db.Transaction(func(tx *gorm.DB) error {
		if original.ProviderOrderID == "" {
			if err := lockNodeTrade(tx, original.NodeMerchantID, r.TradeNo); err != nil {
				return err
			}
		}
		o, err := selectTopupOrderForCallbackWithDB(tx, original.Id, "", "")
		if err != nil {
			return err
		}
		current = o
		if !isNodeTopupOrder(o) || o.Source != TopupOrderSourceTopUpAPI || !o.nodeMerchantMatches() ||
			o.TransactionID != original.TransactionID || o.StatusMessage == nodeReview || r.validateOrder(o) != nil ||
			(o.NodeUpstreamID != "" && upstreamID != "" && o.NodeUpstreamID != upstreamID) {
			return nodeEvidenceError()
		}
		if o.Status == TopupOrderStatusFulfilled || o.Status == TopupOrderStatusCanceled || o.Status == TopupOrderStatusFailed {
			if o.Status != TopupOrderStatusFulfilled && r.Status == "paid" {
				return nodeEvidenceError()
			}
			if o.Status == TopupOrderStatusFulfilled && upstreamID != "" && o.NodeUpstreamID == "" {
				return tx.Model(&o).UpdateColumn("node_upstream_id", upstreamID).Error
			}
			return nil
		}
		if o.StatusMessage == TopupErrorPaymentRefundReview || o.NodeRefundState != "" {
			return nodeRefundError(o)
		}
		if o.ProviderOrderID == "" && o.NodeMerchantID != "" {
			var count int64
			if err := tx.Model(&NodeRefundEvent{}).Where("merchant_id=? AND trade_no=?", o.NodeMerchantID, r.TradeNo).Count(&count).Error; err != nil {
				return err
			}
			if count > 0 {
				o.ProviderOrderID = r.TradeNo
				o.NodeRefundState = "refund_verifying"
				o.StatusMessage = TopupErrorPaymentRefundReview
				o.RedirectURL = ""
				o.NodeCreateUntil = 0
				current = o
				outcome = nodeRefundError(o)
				return tx.Save(&o).Error
			}
		}
		if o.StatusMessage == TopupErrorPaymentRefundPending && r.Status != "refunded" && r.Status != "partially_refunded" &&
			!(path == nodePaymentQueryPath && r.Status == "paid" && original.StatusMessage == TopupErrorPaymentRefundPending) {
			return nodeRefundError(o)
		}

		now := time.Now().Unix()
		o.NodeCreateUntil = 0
		o.LastQueryAt = now
		o.QueryFailed = false
		if upstreamID != "" && (r.Status == "creating" || r.Status == "pending") {
			// A notification can arrive before a read replica observes the payment.
			return NewTopupFlowError(TopupErrorPaymentQueryFailed, "等待 Node 确认支付状态", nil)
		}
		if o.ProviderOrderID == "" && path != nodePaymentCreatePath && r.Status != "paid" {
			return nodeEvidenceError()
		}
		o.ProviderOrderID = r.TradeNo
		if upstreamID != "" {
			o.NodeUpstreamID = upstreamID
		}
		if r.ExpiresAt != "" {
			expiry, err := time.Parse(time.RFC3339Nano, r.ExpiresAt)
			if err != nil {
				return nodeEvidenceError()
			}
			o.NodeExpiresAt = expiry.Unix()
		}
		switch r.Status {
		case "refund_pending", "partially_refunded", "refunded":
			o.StatusMessage = TopupErrorPaymentRefundReview
			if r.Status == "refund_pending" {
				o.StatusMessage = TopupErrorPaymentRefundPending
			}
			outcome = nodeRefundError(o)
		case "paid":
			paid, err := time.Parse(time.RFC3339Nano, r.PaidAt)
			if err != nil || paid.Unix() <= 0 {
				if path != nodePaymentCreatePath && original.ProviderOrderID == "" {
					return NewTopupFlowError(TopupErrorPaymentQueryFailed, "无法核实支付时间", nil)
				}
				o.QueryFailed = true
				o.RedirectURL = ""
				outcome = NewTopupFlowError(TopupErrorPaymentResponseInvalid, "Node 支付时间无效，等待复核", nil)
				break
			}
			if o.PaidAt > 0 && o.PaidAt != paid.Unix() {
				return nodeEvidenceError()
			}
			o.PaidAt = paid.Unix()
			o.Status = TopupOrderStatusPaid
			o.StatusMessage = ""
			o.NodeCancelRequested = false
		case "creating", "pending", "cancelled", "canceled", "failed":
			if o.Status == TopupOrderStatusPaid {
				// A stale unpaid response cannot undo a concurrent success.
				if original.Status == TopupOrderStatusPaid {
					return nodeEvidenceError()
				}
				return nil
			}
			if r.Status == "failed" || r.Status == "cancelled" || r.Status == "canceled" {
				o.Status = TopupOrderStatusCanceled
				if r.Status == "failed" {
					o.Status = TopupOrderStatusFailed
				}
				o.NodeIntent = ""
				o.NodeCancelRequested = false
			} else {
				if path == nodePaymentCancelPath {
					outcome = NewTopupFlowError(TopupErrorPaymentCancelFailed, "Node 未确认订单已取消", nil)
				}
				if r.Status == "pending" {
					o.Status = TopupOrderStatusPending
					o.RedirectURL = strings.TrimSpace(r.PaymentURL)
					if o.RedirectURL != "" && !validNodeCheckoutURL(o.RedirectURL) {
						return nodeEvidenceError()
					}
				}
			}
		default:
			return nodeEvidenceError()
		}
		o.RedirectURL = o.PaymentLink()
		o.UpdatedAt = now
		if err := tx.Save(&o).Error; err != nil {
			return err
		}
		current = o
		return nil
	})
	if err != nil {
		if TopupErrorCode(err) == TopupErrorPaymentResponseInvalid || strings.Contains(err.Error(), "uidx_topup_node_trade") ||
			strings.Contains(err.Error(), "UNIQUE constraint failed: topup_orders.provider_order_id") || errors.Is(err, gorm.ErrDuplicatedKey) {
			_, err = markNodeReview(db, original)
		}
		return TopupOrder{}, false, err
	}
	if outcome != nil {
		return current, false, outcome
	}
	if current.Status == TopupOrderStatusPaid && r.Status == "paid" {
		fulfilled, now, err := FulfillTopupOrderWithDB(db, current.Id)
		if err != nil && path == nodePaymentCreatePath {
			// Preserve a confirmed receipt if fulfillment must be retried by the worker.
			logger.SysWarnf("[topup.node] fulfillment pending order_id=%s", current.Id)
			return current, false, nil
		}
		return fulfilled, now, err
	}
	return current, false, nil
}
