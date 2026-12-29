package model

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/yeying-community/router/common/helper"
	"github.com/yeying-community/router/common/logger"
	"gorm.io/gorm"
)

type migratedGroupModelPrice struct {
	InputPrice  float64
	OutputPrice float64
	PriceUnit   string
	Components  []GroupModelPriceComponent
	Canonical   string
}

func migrateGroupModelPricingToYYCWithDB(db *gorm.DB) error {
	if db == nil {
		return fmt.Errorf("database handle is nil")
	}
	if err := db.AutoMigrate(&GroupModel{}, &GroupModelPriceComponent{}); err != nil {
		return err
	}
	providerDetails, err := LoadProviderModelDetailsMap(db)
	if err != nil {
		return err
	}
	pricingIndex := buildModelPricingIndexFromProviderDetailsMap(providerDetails)
	currencyRates, err := loadPricingCurrencyRatesWithDB(db)
	if err != nil {
		return err
	}

	groupModels := make([]GroupModel, 0)
	if err := db.Where("enabled = ?", true).Order("\"group\" asc, model asc").Find(&groupModels).Error; err != nil {
		return err
	}
	if len(groupModels) == 0 {
		return nil
	}

	groupIDs := make([]string, 0)
	modelNames := make([]string, 0)
	for _, row := range groupModels {
		groupIDs = append(groupIDs, strings.TrimSpace(row.Group))
		modelNames = append(modelNames, strings.TrimSpace(row.Model))
	}
	groupIDs = normalizeTrimmedValuesPreserveOrder(groupIDs)
	modelNames = normalizeTrimmedValuesPreserveOrder(modelNames)
	groupChannelRows := make([]GroupChannel, 0)
	if err := db.Where("\"group\" IN ?", groupIDs).Find(&groupChannelRows).Error; err != nil {
		return err
	}
	groupChannelRatios := make(map[string]float64, len(groupChannelRows))
	enabledGroupChannels := make(map[string]struct{}, len(groupChannelRows))
	for _, row := range groupChannelRows {
		key := strings.TrimSpace(row.Group) + "\x00" + strings.TrimSpace(row.ChannelId)
		groupChannelRatios[key] = normalizeGroupBillingRatio(row.BillingRatio)
		if row.Enabled {
			enabledGroupChannels[key] = struct{}{}
		}
	}
	routes := make([]GroupModelChannel, 0)
	if err := db.Where("\"group\" IN ? AND model IN ? AND channel_id <> ''", groupIDs, modelNames).
		Order("\"group\" asc, model asc, channel_id asc").Find(&routes).Error; err != nil {
		return err
	}
	channelIDs := make([]string, 0, len(routes))
	for _, route := range routes {
		channelIDs = append(channelIDs, strings.TrimSpace(route.ChannelId))
	}
	channelIDs = normalizeTrimmedValuesPreserveOrder(channelIDs)
	channels := make([]PlatformChannel, 0, len(channelIDs))
	if len(channelIDs) > 0 {
		if err := db.Where("id IN ?", channelIDs).Find(&channels).Error; err != nil {
			return err
		}
	}
	channelByID := make(map[string]PlatformChannel, len(channels))
	for _, channel := range channels {
		channel.NormalizeIdentity()
		channelByID[strings.TrimSpace(channel.Id)] = channel
	}
	channelModels := make([]ChannelModel, 0)
	if len(channelIDs) > 0 {
		if err := db.Where("channel_id IN ?", channelIDs).Order("channel_id asc, model asc").Find(&channelModels).Error; err != nil {
			return err
		}
	}
	modelsByChannel := make(map[string][]ChannelModel, len(channelIDs))
	for _, row := range channelModels {
		normalizeChannelModelRow(&row)
		modelsByChannel[row.ChannelId] = append(modelsByChannel[row.ChannelId], row)
	}
	if err := attachChannelModelPriceComponentsWithDB(db, modelsByChannel); err != nil {
		return err
	}

	routesByKey := make(map[string][]GroupModelChannel)
	for _, route := range routes {
		groupID := strings.TrimSpace(route.Group)
		channelID := strings.TrimSpace(route.ChannelId)
		if _, enabled := enabledGroupChannels[groupID+"\x00"+channelID]; !enabled {
			continue
		}
		key := groupID + "\x00" + strings.TrimSpace(route.Model)
		channel, ok := channelByID[channelID]
		if !ok {
			routesByKey[key] = append(routesByKey[key], route)
			continue
		}
		if channel.Status != ChannelStatusEnabled {
			continue
		}
		routesByKey[key] = append(routesByKey[key], route)
	}

	pricingIssues := make([]string, 0)
	for _, groupModel := range groupModels {
		groupID := strings.TrimSpace(groupModel.Group)
		modelName := strings.TrimSpace(groupModel.Model)
		if groupModel.PricingConfigured {
			continue
		}
		key := groupID + "\x00" + modelName
		candidates := routesByKey[key]
		if len(candidates) == 0 {
			pricingIssues = append(pricingIssues, fmt.Sprintf("group %s model %s has no enabled channel candidates", groupID, modelName))
			continue
		}
		sort.Slice(candidates, func(i, j int) bool { return candidates[i].ChannelId < candidates[j].ChannelId })
		var expected *migratedGroupModelPrice
		var modelIssue string
		for _, route := range candidates {
			channelID := strings.TrimSpace(route.ChannelId)
			channel, ok := channelByID[channelID]
			if !ok {
				modelIssue = fmt.Sprintf("group %s model %s references missing channel %s", groupID, modelName, channelID)
				break
			}
			channelModel, ok := selectGroupPricingChannelModel(modelsByChannel[channelID], modelName, route.UpstreamModel)
			if !ok {
				modelIssue = fmt.Sprintf("group %s model %s has no selected published price row in channel %s", groupID, modelName, channelID)
				break
			}
			groupChannelRatio := groupChannelRatios[groupID+"\x00"+channelID]
			if _, exists := groupChannelRatios[groupID+"\x00"+channelID]; !exists {
				groupChannelRatio = 1
			}
			effectiveRatio := groupChannelRatio * normalizeGroupModelChannelBillingRatio(route.BillingRatio)
			var candidate migratedGroupModelPrice
			if effectiveRatio == 0 {
				candidate = zeroMigratedGroupModelPrice(modelName)
			} else {
				resolved, err := resolveChannelModelPricingWithIndex(pricingIndex, channel.GetChannelProtocol(), []ChannelModel{channelModel}, modelName)
				if err != nil {
					modelIssue = fmt.Sprintf("group %s model %s channel %s price cannot be resolved: %v", groupID, modelName, channelID, err)
					break
				}
				candidate, err = convertChannelPricingToGroupYYC(resolved, effectiveRatio, currencyRates)
				if err != nil {
					modelIssue = fmt.Sprintf("group %s model %s channel %s price cannot be converted to YYC: %v", groupID, modelName, channelID, err)
					break
				}
			}
			if expected == nil {
				expected = &candidate
				continue
			}
			if !equalMigratedGroupModelPrices(*expected, candidate) {
				modelIssue = fmt.Sprintf("group %s model %s has inconsistent effective YYC prices across enabled channel candidates (channel %s differs)", groupID, modelName, channelID)
				break
			}
		}
		if modelIssue != "" {
			pricingIssues = append(pricingIssues, modelIssue)
			continue
		}
		if expected == nil {
			pricingIssues = append(pricingIssues, fmt.Sprintf("group %s model %s has no price candidate", groupID, modelName))
			continue
		}
		if err := persistMigratedGroupModelPrice(db, groupID, modelName, *expected); err != nil {
			return err
		}
	}
	if len(pricingIssues) > 0 {
		visibleIssues := pricingIssues
		if len(visibleIssues) > 20 {
			visibleIssues = append(append([]string{}, visibleIssues[:20]...), fmt.Sprintf("and %d more model(s)", len(pricingIssues)-20))
		}
		logger.SysWarnf("group model pricing migration left %d model(s) without a migrated price: %s", len(pricingIssues), strings.Join(visibleIssues, "; "))
	}
	return nil
}

func zeroMigratedGroupModelPrice(modelName string) migratedGroupModelPrice {
	unit := defaultPriceUnitByType(normalizeModelType("", modelName), modelName)
	price := migratedGroupModelPrice{PriceUnit: unit}
	price.Canonical = canonicalGroupModelPrice(0, 0, unit, nil)
	return price
}

func loadPricingCurrencyRatesWithDB(db *gorm.DB) (map[string]float64, error) {
	rows := make([]BillingCurrency, 0)
	if err := db.Find(&rows).Error; err != nil {
		return nil, err
	}
	rates := map[string]float64{BillingCurrencyCodeYYC: 1}
	for _, row := range rows {
		code := normalizeBillingCurrencyCode(row.Code)
		if code == "" {
			continue
		}
		if row.Status != BillingCurrencyStatusEnabled || row.ChargeRate <= 0 || math.IsNaN(row.ChargeRate) || math.IsInf(row.ChargeRate, 0) {
			continue
		}
		rates[code] = row.ChargeRate
	}
	return rates, nil
}

func selectGroupPricingChannelModel(rows []ChannelModel, groupModel string, routeUpstreamModel string) (ChannelModel, bool) {
	groupModel = strings.TrimSpace(groupModel)
	routeUpstreamModel = NormalizeGroupModelChannelUpstreamModel(groupModel, routeUpstreamModel)
	bestScore := -1
	var selected ChannelModel
	for _, row := range rows {
		if !row.Selected || !row.PublishEnabled {
			continue
		}
		if strings.TrimSpace(row.DisabledReason) != "" || row.DisabledAt > 0 {
			continue
		}
		score := -1
		if strings.TrimSpace(row.PublishedModel) == groupModel {
			score = 5
		} else if strings.TrimSpace(row.Model) == groupModel {
			score = 4
		} else if strings.TrimSpace(row.UpstreamModel) == routeUpstreamModel {
			score = 3
		} else if strings.TrimSpace(row.Model) == routeUpstreamModel {
			score = 2
		}
		if score < 0 {
			continue
		}
		if bestScore >= score {
			return ChannelModel{}, false
		}
		bestScore = score
		selected = row
	}
	if bestScore < 0 {
		return ChannelModel{}, false
	}
	selected.Model = groupModel
	selected.UpstreamModel = routeUpstreamModel
	selected.Selected = true
	return selected, true
}

func convertChannelPricingToGroupYYC(pricing ResolvedModelPricing, ratio float64, currencyRates map[string]float64) (migratedGroupModelPrice, error) {
	if math.IsNaN(ratio) || math.IsInf(ratio, 0) || ratio < 0 {
		return migratedGroupModelPrice{}, fmt.Errorf("effective billing ratio is invalid")
	}
	unit := strings.TrimSpace(strings.ToLower(pricing.PriceUnit))
	inputPrice, outputPrice := pricing.InputPrice, pricing.OutputPrice
	if unit == ProviderPriceUnitPer1KTokens {
		inputPrice, outputPrice, unit = NormalizeTokenPrices(inputPrice, outputPrice, unit)
	}
	if !validGroupModelPriceUnit(unit) {
		return migratedGroupModelPrice{}, fmt.Errorf("unsupported model price unit %q", unit)
	}
	rate, ok := currencyRates[normalizeBillingCurrencyCode(pricing.Currency)]
	if !ok {
		return migratedGroupModelPrice{}, fmt.Errorf("billing currency conversion rate unavailable for %s", normalizeBillingCurrencyCode(pricing.Currency))
	}
	inputPrice, err := scaleGroupPrice(inputPrice, rate, ratio)
	if err != nil {
		return migratedGroupModelPrice{}, err
	}
	outputPrice, err = scaleGroupPrice(outputPrice, rate, ratio)
	if err != nil {
		return migratedGroupModelPrice{}, err
	}
	components, err := groupPricingComponentsFromSupplierPrice(pricing.PriceComponents)
	if err != nil {
		return migratedGroupModelPrice{}, err
	}
	groupComponents := make([]GroupModelPriceComponent, 0, len(components))
	for _, component := range components {
		componentUnit := strings.TrimSpace(strings.ToLower(component.PriceUnit))
		componentInput, componentOutput := component.InputPrice, component.OutputPrice
		if componentUnit == ProviderPriceUnitPer1KTokens {
			componentInput, componentOutput, componentUnit = NormalizeTokenPrices(componentInput, componentOutput, componentUnit)
		}
		if !validGroupModelPriceUnit(componentUnit) {
			return migratedGroupModelPrice{}, fmt.Errorf("unsupported price unit %q for component %s", componentUnit, component.Component)
		}
		componentCurrency := normalizeBillingCurrencyCode(component.Currency)
		componentRate, ok := currencyRates[componentCurrency]
		if !ok {
			return migratedGroupModelPrice{}, fmt.Errorf("billing currency conversion rate unavailable for component %s currency %s", component.Component, componentCurrency)
		}
		componentInput, err = scaleGroupPrice(componentInput, componentRate, ratio)
		if err != nil {
			return migratedGroupModelPrice{}, fmt.Errorf("component %s input price: %w", component.Component, err)
		}
		componentOutput, err = scaleGroupPrice(componentOutput, componentRate, ratio)
		if err != nil {
			return migratedGroupModelPrice{}, fmt.Errorf("component %s output price: %w", component.Component, err)
		}
		windowJSON := ""
		if component.PriceWindow != nil {
			encoded, err := json.Marshal(component.PriceWindow)
			if err != nil {
				return migratedGroupModelPrice{}, err
			}
			windowJSON = string(encoded)
		}
		groupComponents = append(groupComponents, GroupModelPriceComponent{
			Component: component.Component, Condition: component.Condition,
			InputPrice: componentInput, OutputPrice: componentOutput,
			PriceUnit: componentUnit, Currency: BillingCurrencyCodeYYC,
			PriceWindowJSON: windowJSON, EffectiveFrom: component.EffectiveFrom,
			EffectiveUntil: component.EffectiveUntil, SortOrder: component.SortOrder,
		})
	}
	sort.Slice(groupComponents, func(i, j int) bool {
		left := groupComponents[i]
		right := groupComponents[j]
		if left.Component != right.Component {
			return left.Component < right.Component
		}
		if left.Condition != right.Condition {
			return left.Condition < right.Condition
		}
		return left.PriceUnit < right.PriceUnit
	})
	return migratedGroupModelPrice{
		InputPrice: inputPrice, OutputPrice: outputPrice, PriceUnit: unit,
		Components: groupComponents,
		Canonical:  canonicalGroupModelPrice(inputPrice, outputPrice, unit, groupComponents),
	}, nil
}

func groupPricingComponentsFromSupplierPrice(components []ProviderModelPriceComponentDetail) ([]ProviderModelPriceComponentDetail, error) {
	result := make([]ProviderModelPriceComponentDetail, 0, len(components))
	for _, component := range NormalizeProviderModelPriceComponents(components) {
		if component.Component == ProviderModelPriceComponentRealtimeText || component.Component == ProviderModelPriceComponentRealtimeAudio {
			continue
		}
		if component.PriceWindow != nil || strings.TrimSpace(component.EffectiveFrom) != "" || strings.TrimSpace(component.EffectiveUntil) != "" || hasSupplierRegionOrTimeWindowCondition(component.Condition) {
			continue
		}
		if err := validateGroupModelPriceComponent(component); err != nil {
			return nil, fmt.Errorf("component %s condition %q cannot be migrated to group price: %w", component.Component, component.Condition, err)
		}
		result = append(result, component)
	}
	return result, nil
}

func hasSupplierRegionOrTimeWindowCondition(condition string) bool {
	for _, rawPart := range strings.Split(condition, ";") {
		pair := strings.SplitN(strings.TrimSpace(rawPart), "=", 2)
		if len(pair) != 2 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(pair[0]))
		if key == "region" || key == "time_window" {
			return true
		}
	}
	return false
}

func scaleGroupPrice(price float64, currencyRate float64, ratio float64) (float64, error) {
	if math.IsNaN(price) || math.IsInf(price, 0) || price < 0 || math.IsNaN(currencyRate) || math.IsInf(currencyRate, 0) || currencyRate <= 0 {
		return 0, fmt.Errorf("price or currency rate is invalid")
	}
	value := price * currencyRate * ratio
	if math.IsNaN(value) || math.IsInf(value, 0) || value < 0 {
		return 0, fmt.Errorf("converted YYC price is invalid")
	}
	return value, nil
}

func canonicalGroupModelPrice(inputPrice float64, outputPrice float64, unit string, components []GroupModelPriceComponent) string {
	parts := []string{strings.TrimSpace(strings.ToLower(unit)), fmt.Sprintf("%.12g", inputPrice), fmt.Sprintf("%.12g", outputPrice)}
	for _, component := range components {
		parts = append(parts,
			component.Component, component.Condition, strings.TrimSpace(strings.ToLower(component.PriceUnit)),
			fmt.Sprintf("%.12g", component.InputPrice), fmt.Sprintf("%.12g", component.OutputPrice),
			component.PriceWindowJSON, component.EffectiveFrom, component.EffectiveUntil,
		)
	}
	return strings.Join(parts, "\x00")
}

func equalMigratedGroupModelPrices(left migratedGroupModelPrice, right migratedGroupModelPrice) bool {
	return left.Canonical == right.Canonical
}

func persistMigratedGroupModelPrice(db *gorm.DB, groupID string, modelName string, pricing migratedGroupModelPrice) error {
	now := helper.GetTimestamp()
	if err := db.Model(&GroupModel{}).Where("\"group\" = ? AND model = ?", groupID, modelName).Updates(map[string]any{
		"pricing_configured": true,
		"input_price":        pricing.InputPrice,
		"output_price":       pricing.OutputPrice,
		"price_unit":         pricing.PriceUnit,
		"currency":           BillingCurrencyCodeYYC,
		"updated_at":         now,
	}).Error; err != nil {
		return fmt.Errorf("group model pricing migration: save group %s model %s: %w", groupID, modelName, err)
	}
	if err := db.Where("\"group\" = ? AND model = ?", groupID, modelName).Delete(&GroupModelPriceComponent{}).Error; err != nil {
		return err
	}
	for index := range pricing.Components {
		pricing.Components[index].Group = groupID
		pricing.Components[index].Model = modelName
		pricing.Components[index].Currency = BillingCurrencyCodeYYC
		pricing.Components[index].UpdatedAt = now
		if pricing.Components[index].SortOrder == 0 {
			pricing.Components[index].SortOrder = index + 1
		}
	}
	if len(pricing.Components) == 0 {
		return nil
	}
	return db.Create(&pricing.Components).Error
}
