package model

import (
	"fmt"
	"math"
	"strings"

	"github.com/yeying-community/router/common/logger"
	"gorm.io/gorm"
)

// GroupModelServiceability is the single runtime decision used when a group
// model is exposed or selected. GroupModel rows are intentionally retained for
// administration even when this decision is false.
type GroupModelServiceability struct {
	Channels      map[string]map[string]bool `json:"-"`
	GroupID       string                     `json:"group_id"`
	Model         string                     `json:"model"`
	Available     bool                       `json:"available"`
	Reason        string                     `json:"reason,omitempty"`
	ChannelCount  int                        `json:"channel_count"`
	EndpointCount int                        `json:"endpoint_count"`
	PricingReady  bool                       `json:"pricing_ready"`
}

const (
	GroupModelServiceabilityReasonGroupModelDisabled = "group_model_disabled"
	GroupModelServiceabilityReasonGroupDisabled      = "group_disabled"
	GroupModelServiceabilityReasonNoChannel          = "no_channel"
	GroupModelServiceabilityReasonNoEndpoint         = "no_endpoint"
	GroupModelServiceabilityReasonPricingMissing     = "pricing_not_configured"
	GroupModelServiceabilityReasonPricingInvalid     = "pricing_invalid"
)

func groupModelPricingReady(row GroupModel) (bool, string) {
	if !row.PricingConfigured {
		return false, GroupModelServiceabilityReasonPricingMissing
	}
	if strings.TrimSpace(row.Currency) != BillingCurrencyCodeYYC ||
		!validGroupModelPriceUnit(row.PriceUnit) ||
		math.IsNaN(row.InputPrice) || math.IsInf(row.InputPrice, 0) || row.InputPrice < 0 ||
		math.IsNaN(row.OutputPrice) || math.IsInf(row.OutputPrice, 0) || row.OutputPrice < 0 {
		return false, GroupModelServiceabilityReasonPricingInvalid
	}
	return true, ""
}

// LoadGroupModelServiceability reads only routing metadata. An empty name list
// means all models of this group. Never hydrate channel keys for catalogue checks.
func LoadGroupModelServiceability(db *gorm.DB, group string, names []string, path string) (map[string]GroupModelServiceability, error) {
	if db == nil || strings.TrimSpace(group) == "" {
		return nil, fmt.Errorf("group and database are required")
	}
	result := make(map[string]GroupModelServiceability)
	var rows []struct {
		GroupModel
		Adapter                         string
		GroupEnabled                    bool
		ChannelID, Endpoint             string
		OfficialModel, OfficialProvider string
		Tags, SupportedEndpoints        string
		Tested                          bool
	}
	q := db.Table("group_models AS gm").
		Select(`gm.*, g.enabled AS group_enabled, cm.channel_id, ep.endpoint, ep.adapter, tr.last_supported AS tested,
 pm.provider AS official_provider, pm.model AS official_model, pm.tags, pm.supported_endpoints`).
		Joins(`JOIN groups g ON g.id=gm."group"`).
		Joins(`LEFT JOIN group_model_channels b ON b."group"=gm."group" AND b.model=gm.model`).
		Joins(`LEFT JOIN group_channels gc ON gc."group"=b."group" AND gc.channel_id=b.channel_id AND gc.enabled`).
		Joins("LEFT JOIN platform_channels c ON c.id=gc.channel_id AND c.status IN ?", []int{ChannelStatusEnabled, ChannelStatusHalfOpen}).
		Joins(`LEFT JOIN channel_models cm ON cm.channel_id=c.id AND cm.selected AND cm.publish_enabled AND COALESCE(cm.disabled_at,0)=0
 AND COALESCE(NULLIF(b.upstream_model,''),gm.model) IN (cm.model,cm.upstream_model)`).
		Joins(`LEFT JOIN channel_model_endpoints ep ON ep.channel_id=cm.channel_id AND ep.model=cm.model AND ep.enabled AND COALESCE(ep.disabled_at,0)=0`).
		Joins(`LEFT JOIN channel_model_endpoint_test_results tr ON tr.channel_id=ep.channel_id AND tr.model=ep.model AND tr.endpoint=ep.endpoint AND tr.last_test_status=?`, ChannelModelEndpointTestStatusSuccess).
		Joins(`LEFT JOIN provider_models pm ON pm.provider=COALESCE(NULLIF(cm.provider,''),NULLIF(b.provider,''),gm.provider)
 AND pm.model=COALESCE(NULLIF(cm.upstream_model,''),cm.model) AND NOT pm.is_deleted AND pm.status=?`, ProviderModelStatusActive).
		Where(`gm."group"=?`, group)
	if len(names) > 0 {
		q = q.Where("gm.model IN ?", names)
	}
	if err := q.Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		s, ok := result[row.Model]
		if !ok {
			s = GroupModelServiceability{GroupID: group, Model: row.Model, Channels: make(map[string]map[string]bool)}
			s.PricingReady, s.Reason = groupModelPricingReady(row.GroupModel)
			switch {
			case !row.GroupEnabled:
				s.Reason = GroupModelServiceabilityReasonGroupDisabled
			case !row.Enabled:
				s.Reason = GroupModelServiceabilityReasonGroupModelDisabled
			case s.PricingReady:
				s.Reason = GroupModelServiceabilityReasonNoChannel
			}
			result[row.Model] = s
		}
		if !row.GroupEnabled || !row.Enabled || !s.PricingReady || row.ChannelID == "" {
			continue
		}
		if !s.Available {
			s.Reason = GroupModelServiceabilityReasonNoEndpoint
			result[row.Model] = s
		}
		if !row.Tested || row.OfficialModel == "" {
			continue
		}
		tags := splitProviderModelTags(row.Tags)
		kind := ProviderModelTypeFromTags(tags)
		if kind == "" || ProviderModelTagsContain(tags, ProviderModelTagNativeAdapterRequired) {
			continue
		}
		allowed := NormalizeProviderModelSupportedEndpoints(kind, splitProviderModelSupportedEndpoints(row.SupportedEndpoints))
		if len(allowed) == 0 {
			allowed = DefaultProviderModelSupportedEndpoints(row.OfficialProvider, kind, row.OfficialModel)
		}
		ep := NormalizeRequestedChannelModelEndpoint(row.Endpoint)
		if ep == "" || !containsNormalizedEndpoint(allowed, ep) || !IsChannelModelEndpointRouteSupportedWithBinding(kind, ep, ChannelModelEndpoint{Endpoint: ep, Adapter: row.Adapter}) {
			continue
		}
		if path != "" {
			if supported, _ := IsChannelModelRequestEndpointSupportedByEndpointMap(map[string]bool{ep: true}, path); !supported {
				continue
			}
		}
		if s.Channels[row.ChannelID] == nil {
			s.Channels[row.ChannelID] = map[string]bool{}
			s.ChannelCount++
		}
		if !s.Channels[row.ChannelID][ep] {
			s.Channels[row.ChannelID][ep] = true
			s.EndpointCount++
		}
		s.Available = true
		s.Reason = ""
		result[row.Model] = s
	}
	return result, nil
}

func EvaluateGroupModelServiceabilityWithDB(db *gorm.DB, group, name, path string) (GroupModelServiceability, error) {
	rows, err := LoadGroupModelServiceability(db, group, []string{name}, path)
	if err != nil {
		return GroupModelServiceability{}, err
	}
	if row, ok := rows[name]; ok {
		return row, nil
	}
	return GroupModelServiceability{GroupID: group, Model: name, Reason: GroupModelServiceabilityReasonGroupModelDisabled}, nil
}

func checkGroupServiceability(db *gorm.DB) {
	var ids []string
	if err := db.Model(&GroupCatalog{}).Where("enabled").Pluck("id", &ids).Error; err != nil {
		logger.SysWarnf("group preflight: %v", err)
		return
	}
	for _, id := range ids {
		states, err := LoadGroupModelServiceability(db, id, nil, "")
		if err != nil {
			logger.SysWarnf("group preflight group=%s: %v", id, err)
			continue
		}
		for _, s := range states {
			if !s.Available && s.Reason != GroupModelServiceabilityReasonGroupModelDisabled {
				logger.SysWarnf("group preflight group=%s model=%s reason=%s", id, s.Model, s.Reason)
			}
		}
	}
}
