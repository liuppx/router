package topup

import (
	"strings"
	"sync"
	"time"

	"github.com/yeying-community/router/common/helper"
	"github.com/yeying-community/router/common/logger"
	"github.com/yeying-community/router/internal/admin/model"
)

const (
	topupReconcileLoopIntervalSeconds = 45
	topupReconcileCooldownSeconds     = 30
	topupReconcileBatchSize           = 20
	topupReconcileWarningCooldown     = 15 * time.Minute
)

var startTopupReconcileWorkerOnce sync.Once

func StartTopupReconcileWorker() {
	startTopupReconcileWorkerOnce.Do(func() {
		go runTopupReconcileWorker()
	})
}

func runTopupReconcileWorker() {
	logger.SysLog("[topup.reconcile] worker started")
	ticker := time.NewTicker(topupReconcileLoopIntervalSeconds * time.Second)
	defer ticker.Stop()

	for {
		model.RunPeriodicJob("topup_reconcile", topupReconcileLoopIntervalSeconds*time.Second, runTopupReconcileOnce)
		<-ticker.C
	}
}

func runTopupReconcileOnce() {
	if err := model.ReconcileNodeRefundsWithDB(model.DB, topupReconcileBatchSize); err != nil {
		logger.SysWarnf("[topup.reconcile] refund verification failed: %v", err)
	}
	maxUpdatedAt := helper.GetTimestamp() - topupReconcileCooldownSeconds
	summary, err := model.ListTopupReconcileSummary(model.DB, maxUpdatedAt)
	if err != nil {
		logger.SysWarnf("[topup.reconcile] summary failed: %v", err)
	}
	for _, row := range summary {
		if row.State != "configuration_required" && row.State != "review_required" && !strings.HasPrefix(row.State, "refund_") {
			continue
		}
		claimed, err := model.ClaimTopupReconcileWarning(model.DB, row, helper.GetTimestamp(), int64(topupReconcileWarningCooldown/time.Second))
		if err != nil {
			logger.SysWarnf("[topup.reconcile] warning cooldown failed: %v", err)
		} else if claimed {
			logger.SysWarnf("[topup.reconcile] provider=%q reason=%s orders=%d", row.Provider, row.State, row.Count)
		}
	}
	rows, err := model.ListTopupOrderReconcileCandidatesWithDB(model.DB, topupReconcileBatchSize, maxUpdatedAt)
	if err != nil {
		logger.SysWarnf("[topup.reconcile] list candidates failed: %s", err.Error())
		return
	}
	if len(rows) == 0 {
		return
	}

	successCount := 0
	failedCount := 0
	for _, row := range rows {
		if _, err := model.ReconcileTopupOrderWithDB(model.DB, row.Id, row.UserID); err != nil {
			failedCount++
			logger.SysWarnf("[topup.reconcile] refresh failed order_id=%s status=%s err=%s",
				strings.TrimSpace(row.Id),
				strings.TrimSpace(row.Status),
				err.Error(),
			)
			continue
		}
		successCount++
	}
	logger.SysLogf("[topup.reconcile] batch finished success=%d failed=%d", successCount, failedCount)
}
