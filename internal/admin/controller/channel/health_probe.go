package channel

import (
	"context"
	"math/rand"
	"strings"
	"sync"
	"time"

	"github.com/yeying-community/router/common/client"
	"github.com/yeying-community/router/common/logger"
	"github.com/yeying-community/router/internal/admin/healthtrend"
	"github.com/yeying-community/router/internal/admin/model"
	"github.com/yeying-community/router/internal/admin/monitor"
	"gorm.io/gorm"
)

const (
	channelHealthProbeScanInterval = 5 * time.Minute
	channelHealthProbeScanLimit    = 1000
)

var channelHealthProbeWorkerOnce sync.Once

func channelHealthProbeEndpointMatchesModel(row model.ChannelModel, endpointModel string) bool {
	normalizedEndpointModel := strings.TrimSpace(endpointModel)
	if normalizedEndpointModel == "" {
		return false
	}
	for _, candidate := range model.NormalizeProviderLookupCandidates(row.Model, row.UpstreamModel) {
		if candidate == normalizedEndpointModel {
			return true
		}
	}
	return false
}

// selectChannelHealthProbeEndpoint keeps automatic probes aligned with the
// endpoint capabilities that are actually enabled for the channel. The
// channel model's endpoint is only a preference; it must not bypass either
// channel endpoint state or the provider catalog.
func selectChannelHealthProbeEndpoint(db *gorm.DB, row model.ChannelModel) (string, error) {
	if db == nil {
		return "", nil
	}
	channelID := strings.TrimSpace(row.ChannelId)
	candidates := model.NormalizeProviderLookupCandidates(row.Model, row.UpstreamModel)
	if channelID == "" || len(candidates) == 0 {
		return "", nil
	}

	enabledRows, err := model.ListEnabledChannelModelEndpointsByCandidatesWithDB(db, channelID, candidates...)
	if err != nil {
		return "", err
	}
	enabledEndpoints := make([]string, 0, len(enabledRows))
	seenEnabled := make(map[string]struct{}, len(enabledRows))
	for _, endpointRow := range enabledRows {
		if !channelHealthProbeEndpointMatchesModel(row, endpointRow.Model) {
			continue
		}
		endpoint := model.NormalizeRequestedChannelModelEndpoint(endpointRow.Endpoint)
		if endpoint == "" {
			continue
		}
		if _, ok := seenEnabled[endpoint]; ok {
			continue
		}
		seenEnabled[endpoint] = struct{}{}
		enabledEndpoints = append(enabledEndpoints, endpoint)
	}
	if len(enabledEndpoints) == 0 {
		return "", nil
	}

	provider := model.NormalizeGroupModelProviderValue(row.Provider)
	if provider == "" {
		providerByModel, err := model.LoadUniqueProviderMapByModelsWithDB(db, candidates)
		if err != nil {
			return "", err
		}
		provider = model.ResolveProviderFromModelMap(providerByModel, row.UpstreamModel, row.Model)
	}
	if provider == "" {
		return "", nil
	}

	endpointMap, err := model.LoadProviderModelEndpointMapByModelsWithDB(db, provider, candidates)
	if err != nil {
		return "", err
	}
	officialEndpoints := make([]string, 0)
	for _, candidate := range candidates {
		allowed, ok := endpointMap[candidate]
		if !ok {
			continue
		}
		officialEndpoints = allowed
		break
	}
	if len(officialEndpoints) == 0 {
		return "", nil
	}
	officialSet := make(map[string]struct{}, len(officialEndpoints))
	for _, endpoint := range officialEndpoints {
		normalized := model.NormalizeRequestedChannelModelEndpoint(endpoint)
		if normalized != "" {
			officialSet[normalized] = struct{}{}
		}
	}
	compatibleEndpoints := make([]string, 0, len(enabledEndpoints))
	for _, endpoint := range enabledEndpoints {
		if _, ok := officialSet[endpoint]; ok {
			compatibleEndpoints = append(compatibleEndpoints, endpoint)
		}
	}
	if len(compatibleEndpoints) == 0 {
		return "", nil
	}

	preferred := model.NormalizeRequestedChannelModelEndpoint(row.Endpoint)
	for _, endpoint := range compatibleEndpoints {
		if endpoint == preferred {
			return endpoint, nil
		}
	}
	return compatibleEndpoints[0], nil
}

func runChannelHealthProbeScan() {
	if model.DB == nil {
		return
	}
	now := time.Now().Unix()
	if _, err := model.MarkStaleChannelProbeBucketsMissed(model.DB, now); err != nil {
		logger.SysError("failed to mark interrupted channel health probes as missed: " + err.Error())
	}
	bucketStart := healthtrend.BucketStart(now) - healthtrend.BucketIntervalSeconds
	rows := make([]model.ChannelModel, 0)
	if err := model.DB.Model(&model.ChannelModel{}).
		Where("publish_enabled = ? AND selected = ? AND type = ?", true, true, model.ProviderModelTypeText).
		Order("channel_id asc, model asc").
		Find(&rows).Error; err != nil {
		logger.SysError("channel health probe scan failed: " + err.Error())
		return
	}
	modelsByChannel := make(map[string][]model.ChannelModel)
	for _, row := range rows {
		channelID := strings.TrimSpace(row.ChannelId)
		if channelID != "" {
			modelsByChannel[channelID] = append(modelsByChannel[channelID], row)
		}
	}
	created := 0
	for channelID, candidates := range modelsByChannel {
		if created >= channelHealthProbeScanLimit || len(candidates) == 0 {
			break
		}
		channelRow, err := model.GetChannelById(channelID)
		if err != nil || channelRow.Status != model.ChannelStatusEnabled {
			continue
		}
		checkPlatformChannelModelAvailability(channelRow)
		if model.LOG_DB != nil {
			var trafficCount int64
			if err := model.LOG_DB.Model(&model.Log{}).
				Where("channel_id = ? AND created_at >= ? AND created_at < ?", channelID, bucketStart, bucketStart+healthtrend.BucketIntervalSeconds).
				Where("type IN ?", []int{model.LogTypeConsume, model.LogTypeRelayFailure}).
				Where("type <> ? OR ((relay_error_type IS NULL OR LOWER(TRIM(relay_error_type)) <> ?) AND (relay_error_code IS NULL OR LOWER(TRIM(relay_error_code)) <> ?))", model.LogTypeRelayFailure, "client_abort", "request_aborted").
				Count(&trafficCount).Error; err != nil {
				logger.SysError("failed to check channel traffic before health probe: " + err.Error())
				continue
			}
			if trafficCount > 0 {
				continue
			}
		}
		candidate := candidates[rand.Intn(len(candidates))]
		endpoint, err := selectChannelHealthProbeEndpoint(model.DB, candidate)
		if err != nil {
			logger.SysError("failed to select channel health probe endpoint: " + err.Error())
			continue
		}
		if endpoint == "" {
			continue
		}
		claimed, err := model.ClaimChannelProbeBucket(model.DB, channelID, "", bucketStart, candidate.Model, endpoint, now)
		if err != nil {
			logger.SysError("failed to claim channel health probe bucket: " + err.Error())
			continue
		}
		if !claimed {
			continue
		}
		created++
		go func(channelID string, candidate model.ChannelModel, endpoint string, bucketStart int64) {
			results, runErr := RunChannelModelVerifications(
				context.Background(), channelID, "automatic_probe", candidate.Model, []string{candidate.Model},
				[]channelModelTestTargetItem{{Model: candidate.Model, Endpoint: endpoint}}, "", "", "",
			)
			state := model.ChannelProbeObservationFailure
			message := "探测未返回有效结果"
			if runErr != nil {
				logger.SysError("automatic channel probe failed: channel=" + channelID + " model=" + candidate.Model + " endpoint=" + endpoint)
				message = "渠道模型探测失败"
			} else if len(results) > 0 {
				if results[0].Supported && model.NormalizeChannelTestStatus(results[0].Status) == model.ChannelTestStatusSupported {
					state = model.ChannelProbeObservationSuccess
					message = ""
				} else {
					message = "渠道模型探测失败"
				}
			}
			if completeErr := model.CompleteChannelProbeBucket(model.DB, channelID, bucketStart, state, message, time.Now().Unix()); completeErr != nil {
				logger.SysError("failed to complete channel health probe bucket: " + completeErr.Error())
			}
		}(channelID, candidate, endpoint, bucketStart)
	}
	personalCreated := schedulePersonalChannelHealthProbes(bucketStart, now, channelHealthProbeScanLimit-created)
	created += personalCreated
	if created > 0 {
		logger.SysLogf("channel health probe scan scheduled %d verifications", created)
	}
}

func schedulePersonalChannelHealthProbes(bucketStart int64, now int64, limit int) int {
	if model.DB == nil || limit <= 0 {
		return 0
	}
	connections, err := model.ListPersonalChannelsForAdmin()
	if err != nil {
		logger.SysError("failed to list personal channels for health probe: " + err.Error())
		return 0
	}
	created := 0
	for _, connection := range connections {
		if created >= limit || connection.Status != model.PersonalChannelStatusEnabled || len(connection.Models) == 0 {
			continue
		}
		personalCandidate, candidateErr := model.ResolvePersonalChannelCandidate(connection.UserId, model.PersonalChannelIDPrefix+connection.Id)
		if candidateErr == nil {
			checkPersonalChannelModelAvailability(connection.UserId, connection.Id, personalCandidate)
		}
		channelID := model.PersonalChannelIDPrefix + connection.Id
		if model.LOG_DB != nil {
			var trafficCount int64
			if err := model.LOG_DB.Model(&model.Log{}).
				Where("(channel_id = ? OR personal_provider_id = ?) AND created_at >= ? AND created_at < ?", channelID, connection.Id, bucketStart, bucketStart+healthtrend.BucketIntervalSeconds).
				Where("type IN ?", []int{model.LogTypeConsume, model.LogTypeRelayFailure}).
				Where("type <> ? OR ((relay_error_type IS NULL OR LOWER(TRIM(relay_error_type)) <> ?) AND (relay_error_code IS NULL OR LOWER(TRIM(relay_error_code)) <> ?))", model.LogTypeRelayFailure, "client_abort", "request_aborted").
				Count(&trafficCount).Error; err != nil {
				logger.SysError("failed to check personal channel traffic before health probe: " + err.Error())
				continue
			}
			if trafficCount > 0 {
				continue
			}
		}
		rows := model.BuildDefaultChannelModelsWithProtocol(connection.Models, personalChannelProtocol(connection.Protocol))
		if len(rows) == 0 {
			continue
		}
		row := rows[rand.Intn(len(rows))]
		row.ChannelId = channelID
		row.Type = model.ProviderModelTypeText
		row.PublishEnabled = true
		row.Selected = true
		endpoint, err := resolveChannelModelTestEndpointForRow(row)
		if err != nil || endpoint == "" {
			continue
		}
		claimed, err := model.ClaimChannelProbeBucket(model.DB, channelID, connection.UserId, bucketStart, row.Model, endpoint, now)
		if err != nil {
			logger.SysError("failed to claim personal channel health probe bucket: " + err.Error())
			continue
		}
		if !claimed {
			continue
		}
		created++
		go runPersonalChannelHealthProbe(connection.UserId, connection.Id, row, endpoint, bucketStart)
	}
	return created
}

func personalChannelProtocol(protocol string) int {
	channel := model.PlatformChannel{Protocol: strings.TrimSpace(protocol)}
	return channel.GetChannelProtocol()
}

func checkPlatformChannelModelAvailability(channelRow *model.PlatformChannel) {
	if channelRow == nil || model.DB == nil {
		return
	}
	configured := channelRow.GetChannelModels()
	if len(configured) == 0 {
		return
	}
	rows, _, err := fetchChannelModelsForAvailability(channelRow.GetProtocol(), channelRow.Key, channelRow.ResolveAPIBaseURL(""), client.HTTPClient.Do)
	if err != nil || len(rows) == 0 {
		return
	}
	missing, err := model.ReconcileChannelModelAvailability(model.DB, channelRow.Id, configured, rows, time.Now().Unix())
	if err != nil {
		logger.SysError("failed to reconcile upstream channel models: " + err.Error())
		return
	}
	for _, item := range missing {
		if err := monitor.NotifyUpstreamModelMissing(channelRow.Id, channelRow.DisplayName(), item.Model, item.UpstreamModel); err != nil {
			logger.SysError("failed to send missing upstream model alert: " + err.Error())
		}
	}
}

func runPersonalChannelHealthProbe(ownerID string, personalID string, row model.ChannelModel, endpoint string, bucketStart int64) {
	channel, err := model.ResolvePersonalChannelCandidate(ownerID, model.PersonalChannelIDPrefix+personalID)
	state := model.ChannelProbeObservationFailure
	message := "个人渠道探测未完成"
	if err == nil && channel != nil {
		ctx, cancel := context.WithTimeout(withChannelHealthProbeContext(context.Background()), channelModelTestTaskTimeout)
		defer cancel()
		row.Endpoint = endpoint
		result, _ := runSingleChannelModelTestWithContextAndStream(ctx, &channel.PlatformChannel, row, nil, "", imageEditTestInput{}, "")
		if result.Supported && model.NormalizeChannelTestStatus(result.Status) == model.ChannelTestStatusSupported {
			state = model.ChannelProbeObservationSuccess
			message = ""
		} else {
			message = "个人渠道上游探测失败"
		}
	} else if err != nil {
		message = "个人渠道配置或凭据不可用"
	}
	if completeErr := model.CompleteChannelProbeBucket(model.DB, model.PersonalChannelIDPrefix+personalID, bucketStart, state, message, time.Now().Unix()); completeErr != nil {
		logger.SysError("failed to complete personal channel health probe bucket: " + completeErr.Error())
	}
}

func checkPersonalChannelModelAvailability(ownerID string, personalID string, channel *model.ChannelCandidate) {
	if channel == nil || model.DB == nil {
		return
	}
	connection, err := model.GetPersonalChannel(ownerID, personalID)
	if err != nil || len(connection.Models) == 0 {
		return
	}
	rows, _, err := fetchChannelModelsForAvailability(channel.GetProtocol(), channel.Key, channel.ResolveAPIBaseURL(""), client.DoPersonalProviderRequest)
	if err != nil || len(rows) == 0 {
		return
	}
	configured := model.BuildDefaultChannelModelsWithProtocol(connection.Models, channel.GetChannelProtocol())
	missing, err := model.ReconcileChannelModelAvailability(model.DB, model.PersonalChannelIDPrefix+personalID, configured, rows, time.Now().Unix())
	if err != nil {
		logger.SysError("failed to reconcile personal upstream models: " + err.Error())
		return
	}
	for _, item := range missing {
		if err := monitor.NotifyUpstreamModelMissing(channel.Id, channel.DisplayName(), item.Model, item.UpstreamModel); err != nil {
			logger.SysError("failed to send personal missing upstream model alert: " + err.Error())
		}
	}
}

func StartChannelHealthProbeWorker() {
	channelHealthProbeWorkerOnce.Do(func() {
		go func() {
			timer := time.NewTimer(time.Minute)
			defer timer.Stop()
			<-timer.C
			runChannelHealthProbeScan()
			ticker := time.NewTicker(channelHealthProbeScanInterval)
			defer ticker.Stop()
			for range ticker.C {
				runChannelHealthProbeScan()
			}
		}()
	})
}
