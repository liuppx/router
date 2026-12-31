package model

import (
	"crypto/sha256"
	"fmt"
	"strings"
	"time"

	"github.com/yeying-community/router/common/config"
	"gorm.io/gorm"
)

func nodeCheckDelay(attempts int) int64 {
	return min(3600, int64(30)<<min(max(attempts, 0), 7))
}

func checkNodeOrder(db *gorm.DB, o TopupOrder, background bool) (TopupOrder, error) {
	if o.Status == TopupOrderStatusFailed {
		return o, nil
	}
	if o.StatusMessage == TopupErrorPaymentRefundReview {
		return TopupOrder{}, nodeRefundError(o)
	}
	now := time.Now().Unix()
	// A cancellation check can perform both query and cancel before releasing the lease.
	until := now + 2*int64(config.TopUpAPITimeoutSecondsValue()) + 5
	claim := db.Model(&TopupOrder{}).Where("id = ? AND user_id = ? AND status = ? AND node_check_until <= ? AND node_create_until <= ?", o.Id, o.UserID, o.Status, now, now)
	if background {
		claim = claim.Where("node_next_check_at <= ?", now)
	}
	result := claim.UpdateColumn("node_check_until", until)
	if result.Error != nil {
		return TopupOrder{}, result.Error
	}
	current, err := GetTopupOrderByIDWithDB(db, o.Id, o.UserID)
	if err != nil || result.RowsAffected == 0 || current.NodeCheckUntil != until || current.Status != o.Status {
		return current, err
	}
	updated, queryErr := refreshNodeOrder(db, current)
	done := time.Now().Unix()
	// Fence an expired worker so it cannot release a newer worker's lease.
	err = db.Model(&TopupOrder{}).Where("id = ? AND node_check_until = ?", o.Id, until).UpdateColumns(map[string]any{
		"node_check_until": done + 30, "node_next_check_at": done + nodeCheckDelay(current.NodeCheckAttempts),
		"node_check_attempts": min(current.NodeCheckAttempts+1, 7),
	}).Error
	if err != nil {
		return TopupOrder{}, err
	}
	return updated, queryErr
}

const nodeProviderSQL = "LOWER(TRIM(COALESCE(provider_name, ''))) = '" + nodePaymentProviderName + "'"

func activePaymentProviderSQL() string {
	switch config.EffectiveTopUpMode() {
	case config.TopUpModeNode:
		return nodeProviderSQL
	case config.TopUpModeAPI:
		return "NOT (" + nodeProviderSQL + ")"
	default:
		return "FALSE"
	}
}

// Keep the payment state separate from the last query outcome. In particular,
// only legacy paid orders bypass provider verification during a retry.
func topupReconcileStatusSQL() string {
	var clauses []string
	if _, err := nodePaymentURL(nodePaymentQueryPath); err != nil {
		clauses = append(clauses, "WHEN "+nodeProviderSQL+" THEN 'configuration_required'")
	}
	if _, err := buildExternalPayQueryURL(); config.EffectiveTopUpMode() == config.TopUpModeAPI && (err != nil || strings.TrimSpace(config.TopUpSignSecret) == "") {
		clauses = append(clauses, "WHEN NOT ("+nodeProviderSQL+") THEN 'configuration_required'")
	}
	return `CASE WHEN o.node_refund_state <> '' THEN o.node_refund_state
 WHEN o.source <> 'top_up_api' OR o.status NOT IN ('created','pending','paid') THEN ''
 WHEN TRIM(COALESCE(o.user_id,'')) = '' THEN 'review_required'
 WHEN (` + nodeProviderSQL + `) AND o.status_message IN ('` + TopupErrorPaymentRefundReview + `','` + nodeReview + `') THEN 'review_required'
 WHEN o.status = 'paid' AND NOT (` + nodeProviderSQL + `) THEN 'fulfillment_pending'
 WHEN TRIM(COALESCE(provider_order_id,'')) = '' AND NOT (
     (` + nodeProviderSQL + `) AND o.status='created' AND o.node_request<>'' AND o.node_merchant_id<>'' AND NOT o.node_cancel_requested
     AND o.created_at > ` + fmt.Sprint(time.Now().Unix()-topupOrderPaymentTTLSeconds) + `) THEN 'review_required'
 ` + strings.Join(clauses, " ") + `
 WHEN query_failed THEN 'query_failed'
 WHEN o.status = 'paid' THEN 'fulfillment_pending' ELSE 'payment_pending' END`
}

type TopupReconcileSummary struct {
	Provider string
	State    string
	Count    int64
}

func ListTopupReconcileSummary(db *gorm.DB, before int64) ([]TopupReconcileSummary, error) {
	var rows []TopupReconcileSummary
	err := db.Table(TopupOrdersTableName+" AS o").Select("LOWER(TRIM(COALESCE(provider_name,''))) AS provider, "+topupReconcileStatusSQL()+" AS state, COUNT(*) AS count").
		Where(activePaymentProviderSQL()).Where("source = ? AND ((status IN ? AND created_at <= ?) OR node_refund_state <> '')", TopupOrderSourceTopUpAPI, []string{TopupOrderStatusPending, TopupOrderStatusCreated, TopupOrderStatusPaid}, before).
		Group("1, 2").Scan(&rows).Error
	return rows, err
}

// Use the scheduler store so cooldown survives process restarts and node changes.
func ClaimTopupReconcileWarning(db *gorm.DB, row TopupReconcileSummary, now, cooldown int64) (bool, error) {
	key := fmt.Sprintf("topup:%x", sha256.Sum256([]byte(row.Provider+"\x00"+row.State)))
	result := db.Exec("INSERT INTO periodic_jobs (name,last_started_at) VALUES (?,?) ON CONFLICT (name) DO UPDATE SET last_started_at=EXCLUDED.last_started_at WHERE periodic_jobs.last_started_at <= ?", key, now, now-cooldown)
	return result.RowsAffected > 0, result.Error
}
