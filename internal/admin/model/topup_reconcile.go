package model

import (
	"crypto/sha256"
	"fmt"
	"strings"
	"time"

	"github.com/yeying-community/router/common/config"
	"gorm.io/gorm"
)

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
	return `CASE WHEN o.source <> 'top_up_api' OR o.status NOT IN ('created','pending','paid') THEN ''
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
		Where(activePaymentProviderSQL()).Where("source = ? AND status IN ? AND updated_at <= ?", TopupOrderSourceTopUpAPI, []string{TopupOrderStatusPending, TopupOrderStatusCreated, TopupOrderStatusPaid}, before).
		Group("1, 2").Scan(&rows).Error
	return rows, err
}

// Use the scheduler store so cooldown survives process restarts and node changes.
func ClaimTopupReconcileWarning(db *gorm.DB, row TopupReconcileSummary, now, cooldown int64) (bool, error) {
	key := fmt.Sprintf("topup:%x", sha256.Sum256([]byte(row.Provider+"\x00"+row.State)))
	result := db.Exec("INSERT INTO periodic_jobs (name,last_started_at) VALUES (?,?) ON CONFLICT (name) DO UPDATE SET last_started_at=EXCLUDED.last_started_at WHERE periodic_jobs.last_started_at <= ?", key, now, now-cooldown)
	return result.RowsAffected > 0, result.Error
}
