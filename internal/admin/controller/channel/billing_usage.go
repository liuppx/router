package channel

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/yeying-community/router/common/config"
	"github.com/yeying-community/router/internal/admin/model"
	channelsvc "github.com/yeying-community/router/internal/admin/service/channel"
	"gorm.io/gorm"
)

type billingServiceUsageRequest struct {
	ChannelID   string            `json:"channel_id,omitempty"`
	Adapter     string            `json:"adapter"`
	Credentials map[string]string `json:"credentials,omitempty"`
	Cursor      string            `json:"cursor,omitempty"`
	Limit       int               `json:"limit,omitempty"`
	Model       string            `json:"model,omitempty"`
}
type billingServiceUsageRecord struct {
	RecordID         string         `json:"record_id"`
	OccurredAt       *time.Time     `json:"occurred_at,omitempty"`
	Model            string         `json:"model,omitempty"`
	InputTokens      int64          `json:"input_tokens,omitempty"`
	OutputTokens     int64          `json:"output_tokens,omitempty"`
	CacheReadTokens  int64          `json:"cache_read_tokens,omitempty"`
	CacheWriteTokens int64          `json:"cache_write_tokens,omitempty"`
	Cost             float64        `json:"cost,omitempty"`
	Currency         string         `json:"currency,omitempty"`
	StatusCode       int            `json:"status_code,omitempty"`
	DurationMS       int64          `json:"duration_ms,omitempty"`
	TTFBMS           int64          `json:"ttfb_ms,omitempty"`
	Metadata         map[string]any `json:"metadata,omitempty"`
}
type billingServiceUsagePage struct {
	ChannelID  string                      `json:"channel_id,omitempty"`
	Adapter    string                      `json:"adapter"`
	Records    []billingServiceUsageRecord `json:"records"`
	NextCursor string                      `json:"next_cursor,omitempty"`
	HasMore    bool                        `json:"has_more"`
	FetchedAt  time.Time                   `json:"fetched_at"`
}
type billingServiceUsageResponse struct {
	Data  billingServiceUsagePage `json:"data"`
	Error *billingServiceError    `json:"error,omitempty"`
}

type channelProviderUsageSyncError struct {
	status int
	code   string
	err    error
}

func (e *channelProviderUsageSyncError) Error() string {
	if e == nil || e.err == nil {
		return "渠道 usage 同步失败"
	}
	return e.err.Error()
}

func (e *channelProviderUsageSyncError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.err
}

func channelProviderUsageError(status int, code string, err error) error {
	if err == nil {
		return nil
	}
	return &channelProviderUsageSyncError{status: status, code: strings.TrimSpace(code), err: err}
}

const billingUsageUnsupportedCode = "usage_unsupported"
const billingUsageUnsupportedRetryInterval = 6 * time.Hour

func channelProviderUsageErrorCode(err error) string {
	var typed *channelProviderUsageSyncError
	if errors.As(err, &typed) {
		return strings.TrimSpace(typed.code)
	}
	return ""
}

func isBillingUsageUnsupportedError(err error) bool {
	return strings.EqualFold(channelProviderUsageErrorCode(err), billingUsageUnsupportedCode)
}

func formatChannelProviderUsageSyncError(err error) string {
	code := channelProviderUsageErrorCode(err)
	message := strings.TrimSpace(err.Error())
	if code == "" {
		return message
	}
	return code + ": " + message
}

// IsChannelProviderUsageUnsupportedState suppresses scheduler hot-retries for
// a stable adapter capability gap. It naturally becomes eligible again after a
// bounded interval so a Billing upgrade can recover without a Router restart.
func IsChannelProviderUsageUnsupportedState(state model.ChannelProviderUsageSyncState, now time.Time) bool {
	if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(state.LastError)), billingUsageUnsupportedCode+":") {
		return false
	}
	if state.UpdatedAt <= 0 {
		return false
	}
	if now.IsZero() {
		now = time.Now()
	}
	return now.Unix()-state.UpdatedAt < int64(billingUsageUnsupportedRetryInterval/time.Second)
}

func fetchBillingUsage(ctx context.Context, req billingServiceUsageRequest) (billingServiceUsagePage, error) {
	base := strings.TrimRight(strings.TrimSpace(config.BillingServiceBaseURL), "/")
	if base == "" {
		return billingServiceUsagePage{}, fmt.Errorf("Billing 服务未配置")
	}
	body, _ := json.Marshal(req)
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/api/v1/internal/billing:usage", strings.NewReader(string(body)))
	if err != nil {
		return billingServiceUsagePage{}, err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
	if key := strings.TrimSpace(config.BillingServiceAPIKey); key != "" {
		request.Header.Set("Authorization", "Bearer "+key)
	}
	resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(request)
	if err != nil {
		return billingServiceUsagePage{}, err
	}
	defer resp.Body.Close()
	decoded := billingServiceUsageResponse{}
	if err := json.NewDecoder(resp.Body).Decode(&decoded); err != nil {
		return billingServiceUsagePage{}, err
	}
	if decoded.Error != nil {
		code := strings.TrimSpace(decoded.Error.Code)
		errCode := code
		status := resp.StatusCode
		if strings.EqualFold(code, "BILLING_USAGE_UNSUPPORTED") {
			errCode = billingUsageUnsupportedCode
			status = http.StatusNotImplemented
		}
		return billingServiceUsagePage{}, channelProviderUsageError(status, errCode, fmt.Errorf("Billing 服务返回 %s: %s", code, decoded.Error.Message))
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return billingServiceUsagePage{}, channelProviderUsageError(resp.StatusCode, "billing_http_error", fmt.Errorf("Billing 服务返回 HTTP %d", resp.StatusCode))
	}
	return decoded.Data, nil
}

func recordChannelProviderUsageSyncFailure(channelID, adapter string, state model.ChannelProviderUsageSyncState, err error) error {
	now := time.Now().Unix()
	state.ChannelId = channelID
	state.Adapter = adapter
	state.LastError = formatChannelProviderUsageSyncError(err)
	if isBillingUsageUnsupportedError(err) {
		// Unsupported is a stable capability conclusion, rather than a transient
		// failure. It remains visible to operations without driving hot retries.
		state.ConsecutiveFailures = 0
	} else {
		state.ConsecutiveFailures++
	}
	state.UpdatedAt = now
	return model.SaveChannelProviderUsageSyncStateWithDB(model.DB, state)
}

func syncChannelProviderUsage(ctx context.Context, channelID string) (map[string]any, error) {
	channel, err := channelsvc.GetByID(channelID)
	if err != nil {
		return nil, channelProviderUsageError(http.StatusNotFound, "channel_not_found", err)
	}
	profile, err := model.GetChannelBillingProfileByChannelIDWithDB(model.DB, channel.Id)
	if err != nil {
		return nil, channelProviderUsageError(http.StatusBadRequest, "billing_profile_invalid", err)
	}
	adapter := resolveBillingServiceAdapter(profile)
	if adapter == "" {
		return nil, channelProviderUsageError(http.StatusBadRequest, "adapter_not_configured", fmt.Errorf("当前渠道未配置 Billing adapter"))
	}
	state, err := model.GetChannelProviderUsageSyncStateWithDB(model.DB, channel.Id, adapter)
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	info, exists, err := findBillingServiceAdapter(ctx, adapter)
	if err != nil {
		return nil, channelProviderUsageError(http.StatusBadGateway, "billing_unavailable", err)
	}
	if !exists {
		return nil, channelProviderUsageError(http.StatusBadRequest, "adapter_not_found", fmt.Errorf("Billing adapter 无效"))
	}
	if !hasBillingServiceCapability(info.Capabilities, billingServiceCapabilityUsage) {
		if err := MarkUsageUnsupported(channel.Id, adapter, state); err != nil {
			return nil, err
		}
		return unsupportedUsageResult(channel.Id, adapter), nil
	}
	query, err := billingQueryForAdapter(channel, profile, info)
	if err != nil {
		return nil, channelProviderUsageError(http.StatusBadRequest, "billing_query_invalid", err)
	}
	return syncUsagePage(ctx, query, state)
}

func MarkUsageUnsupported(id, adapter string, state model.ChannelProviderUsageSyncState) error {
	if IsChannelProviderUsageUnsupportedState(state, time.Now()) {
		return nil
	}
	return recordChannelProviderUsageSyncFailure(id, adapter, state, channelProviderUsageError(http.StatusNotImplemented, billingUsageUnsupportedCode, fmt.Errorf("供应商不支持用量查询")))
}

func unsupportedUsageResult(id, adapter string) map[string]any {
	return map[string]any{"channel_id": id, "adapter": adapter, "status": billingUsageUnsupportedCode, "fetched": 0}
}

func syncUsagePage(ctx context.Context, query billingServiceQueryRequest, state model.ChannelProviderUsageSyncState) (map[string]any, error) {
	adapter := query.Adapter
	page, err := fetchBillingUsage(ctx, billingServiceUsageRequest{ChannelID: query.ChannelID, Adapter: adapter, Credentials: query.Credentials, Cursor: state.Cursor, Limit: 100})
	if err != nil {
		if saveErr := recordChannelProviderUsageSyncFailure(query.ChannelID, adapter, state, err); saveErr != nil {
			return nil, saveErr
		}
		if isBillingUsageUnsupportedError(err) {
			return unsupportedUsageResult(query.ChannelID, adapter), nil
		}
		return nil, channelProviderUsageError(http.StatusBadGateway, channelProviderUsageErrorCode(err), err)
	}
	now := time.Now().Unix()
	count := 0
	for _, item := range page.Records {
		occurred := now
		if item.OccurredAt != nil {
			occurred = item.OccurredAt.Unix()
		}
		metadata, _ := json.Marshal(item.Metadata)
		_, err = model.UpsertChannelProviderUsageRecordWithDB(model.DB, model.ChannelProviderUsageRecord{ChannelId: query.ChannelID, Adapter: adapter, UpstreamRecordId: item.RecordID, OccurredAt: occurred, Model: item.Model, InputTokens: item.InputTokens, OutputTokens: item.OutputTokens, CacheReadTokens: item.CacheReadTokens, CacheWriteTokens: item.CacheWriteTokens, CostAmount: item.Cost, Currency: item.Currency, StatusCode: item.StatusCode, DurationMs: item.DurationMS, TTFBMs: item.TTFBMS, Metadata: string(metadata), FetchedAt: now})
		if err != nil {
			if saveErr := recordChannelProviderUsageSyncFailure(query.ChannelID, adapter, state, err); saveErr != nil {
				return nil, saveErr
			}
			return nil, channelProviderUsageError(http.StatusInternalServerError, "usage_record_persist_failed", err)
		}
		count++
	}
	if usageSyncStatus(state) == billingUsageUnsupportedCode && model.LOG_DB != nil {
		if err := model.ResumeChannelProcurement(model.LOG_DB, query.ChannelID, state.LastSuccessAt); err != nil {
			return nil, channelProviderUsageError(http.StatusInternalServerError, "procurement_resume_failed", err)
		}
	}
	state.ChannelId, state.Adapter, state.Cursor, state.LastSuccessAt, state.LastError, state.ConsecutiveFailures, state.UpdatedAt = query.ChannelID, adapter, page.NextCursor, now, "", 0, now
	if err := model.SaveChannelProviderUsageSyncStateWithDB(model.DB, state); err != nil {
		return nil, channelProviderUsageError(http.StatusInternalServerError, "usage_state_persist_failed", err)
	}
	return map[string]any{"channel_id": query.ChannelID, "adapter": adapter, "status": "ok", "fetched": count, "has_more": page.HasMore, "next_cursor": page.NextCursor}, nil
}

func SyncChannelProviderUsageTask(ctx context.Context, channelID string) (string, error) {
	result, err := syncChannelProviderUsage(ctx, strings.TrimSpace(channelID))
	if err != nil {
		return "", err
	}
	body, err := json.Marshal(result)
	if err != nil {
		return "", err
	}
	return string(body), nil
}

func SyncChannelProviderUsage(c *gin.Context) {
	result, err := syncChannelProviderUsage(c.Request.Context(), c.Param("id"))
	if err != nil {
		status := http.StatusInternalServerError
		var syncErr *channelProviderUsageSyncError
		if errors.As(err, &syncErr) && syncErr.status > 0 {
			status = syncErr.status
		}
		if errors.Is(err, gorm.ErrRecordNotFound) {
			status = http.StatusNotFound
		}
		c.JSON(status, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": result})
}

func GetChannelProviderUsage(c *gin.Context) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "100"))
	offset, _ := strconv.Atoi(c.DefaultQuery("offset", "0"))
	rows, err := model.ListChannelProviderUsageRecordsWithDB(model.DB, c.Param("id"), strings.TrimSpace(c.Query("adapter")), strings.TrimSpace(c.Query("model")), limit, offset)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": rows})
}

// GetChannelProviderUsageSyncState exposes operational health without
// returning the opaque provider cursor or stored credentials.
func GetChannelProviderUsageSyncState(c *gin.Context) {
	channelID := strings.TrimSpace(c.Param("id"))
	adapter := strings.ToLower(strings.TrimSpace(c.Query("adapter")))
	if adapter == "" {
		if profile, err := model.GetChannelBillingProfileByChannelIDWithDB(model.DB, channelID); err == nil {
			adapter = resolveBillingServiceAdapter(profile)
		}
	}
	if adapter == "" {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "adapter 未配置"})
		return
	}
	state, err := model.GetChannelProviderUsageSyncStateWithDB(model.DB, channelID, adapter)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusOK, gin.H{"success": true, "data": gin.H{"channel_id": channelID, "adapter": adapter, "status": "unknown", "error_code": "", "cursor_present": false, "last_success_at": 0, "last_error": "", "consecutive_failures": 0, "updated_at": 0}})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": err.Error()})
		return
	}
	status := usageSyncStatus(state)
	errorCode := ""
	if status == "failed" || status == billingUsageUnsupportedCode {
		if code, _, ok := strings.Cut(state.LastError, ":"); ok {
			errorCode = code
		}
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": gin.H{"channel_id": state.ChannelId, "adapter": state.Adapter, "status": status, "error_code": errorCode, "cursor_present": strings.TrimSpace(state.Cursor) != "", "last_success_at": state.LastSuccessAt, "last_error": state.LastError, "consecutive_failures": state.ConsecutiveFailures, "updated_at": state.UpdatedAt}})
}

func usageSyncStatus(state model.ChannelProviderUsageSyncState) string {
	if strings.HasPrefix(state.LastError, billingUsageUnsupportedCode+":") {
		return billingUsageUnsupportedCode
	}
	if state.LastError != "" {
		return "failed"
	}
	if state.LastSuccessAt == 0 {
		return "not_synced"
	}
	return "ok"
}
