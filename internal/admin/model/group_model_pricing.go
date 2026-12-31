package model

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"github.com/yeying-community/router/common/helper"
	"gorm.io/gorm"
)

type GroupModelPricingInput struct {
	InputPrice      float64                             `json:"input_price"`
	OutputPrice     float64                             `json:"output_price"`
	PriceUnit       string                              `json:"price_unit"`
	PriceComponents []ProviderModelPriceComponentDetail `json:"price_components"`
}

func listGroupModelPriceComponentsWithDB(db *gorm.DB, groupID string, modelNames []string) (map[string][]ProviderModelPriceComponentDetail, error) {
	result := make(map[string][]ProviderModelPriceComponentDetail)
	if db == nil || strings.TrimSpace(groupID) == "" || len(modelNames) == 0 {
		return result, nil
	}
	rows := make([]GroupModelPriceComponent, 0)
	if err := db.Where("\"group\" = ? AND model IN ?", strings.TrimSpace(groupID), normalizeTrimmedValuesPreserveOrder(modelNames)).
		Order("model asc, sort_order asc, component asc, condition asc").Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		window, err := ParseProviderPriceWindow(row.PriceWindowJSON)
		if err != nil {
			return nil, fmt.Errorf("group %s model %s price component %s: %w", row.Group, row.Model, row.Component, err)
		}
		result[row.Model] = append(result[row.Model], ProviderModelPriceComponentDetail{
			Component: row.Component, Condition: row.Condition, PriceWindow: window,
			EffectiveFrom: row.EffectiveFrom, EffectiveUntil: row.EffectiveUntil,
			InputPrice: row.InputPrice, OutputPrice: row.OutputPrice,
			PriceUnit: row.PriceUnit, Currency: BillingCurrencyCodeYYC,
			Source: "group_price", SortOrder: row.SortOrder, UpdatedAt: row.UpdatedAt,
		})
	}
	return result, nil
}

func ResolveGroupModelPricingWithDB(db *gorm.DB, groupID string, modelName string) (ResolvedModelPricing, error) {
	if db == nil {
		return ResolvedModelPricing{}, fmt.Errorf("database handle is nil")
	}
	groupID = strings.TrimSpace(groupID)
	modelName = strings.TrimSpace(modelName)
	if groupID == "" || modelName == "" {
		return ResolvedModelPricing{}, fmt.Errorf("group and model are required")
	}
	row := GroupModel{}
	if err := db.Where("\"group\" = ? AND model = ?", groupID, modelName).Take(&row).Error; err != nil {
		return ResolvedModelPricing{}, err
	}
	if ok, _ := groupModelPricingReady(row); !ok {
		return ResolvedModelPricing{}, fmt.Errorf("group model pricing not configured for %s", modelName)
	}
	components, err := listGroupModelPriceComponentsWithDB(db, groupID, []string{modelName})
	if err != nil {
		return ResolvedModelPricing{}, err
	}
	return ResolvedModelPricing{
		Model: modelName, Provider: NormalizeGroupModelChannelProvider(row.Provider),
		Type: normalizeModelType("", modelName), InputPrice: row.InputPrice, OutputPrice: row.OutputPrice,
		PriceUnit: strings.TrimSpace(row.PriceUnit), Currency: BillingCurrencyCodeYYC,
		Source: "group_price", PriceComponents: components[modelName],
	}, nil
}

func UpdateGroupModelPricingWithDB(db *gorm.DB, groupID string, modelName string, input GroupModelPricingInput) error {
	if db == nil {
		return fmt.Errorf("database handle is nil")
	}
	groupID = strings.TrimSpace(groupID)
	modelName = strings.TrimSpace(modelName)
	if groupID == "" || modelName == "" {
		return fmt.Errorf("group and model are required")
	}
	if math.IsNaN(input.InputPrice) || math.IsInf(input.InputPrice, 0) || input.InputPrice < 0 || math.IsNaN(input.OutputPrice) || math.IsInf(input.OutputPrice, 0) || input.OutputPrice < 0 {
		return fmt.Errorf("YYC model prices must be finite and non-negative")
	}
	unit := strings.TrimSpace(strings.ToLower(input.PriceUnit))
	if !validGroupModelPriceUnit(unit) {
		return fmt.Errorf("unsupported group model price unit: %s", unit)
	}
	now := helper.GetTimestamp()
	components := NormalizeProviderModelPriceComponents(input.PriceComponents)
	for index := range components {
		component := &components[index]
		if math.IsNaN(component.InputPrice) || math.IsInf(component.InputPrice, 0) || component.InputPrice < 0 || math.IsNaN(component.OutputPrice) || math.IsInf(component.OutputPrice, 0) || component.OutputPrice < 0 {
			return fmt.Errorf("YYC component prices must be finite and non-negative: %s", component.Component)
		}
		if !validGroupModelPriceUnit(component.PriceUnit) {
			return fmt.Errorf("unsupported price unit for component %s: %s", component.Component, component.PriceUnit)
		}
		if err := validateGroupModelPriceComponent(*component); err != nil {
			return fmt.Errorf("invalid price component %s: %w", component.Component, err)
		}
		component.Currency = BillingCurrencyCodeYYC
		component.Source = "group_price"
		if component.SortOrder == 0 {
			component.SortOrder = index + 1
		}
		component.UpdatedAt = now
	}
	if input.InputPrice == 0 && input.OutputPrice == 0 && len(components) == 0 {
		// A zero-price model is valid, and is represented by an explicit save.
	}
	return db.Transaction(func(tx *gorm.DB) error {
		row := GroupModel{}
		if err := tx.Where("\"group\" = ? AND model = ?", groupID, modelName).Take(&row).Error; err != nil {
			return err
		}
		if err := tx.Model(&GroupModel{}).Where("\"group\" = ? AND model = ?", groupID, modelName).Updates(map[string]any{
			"pricing_configured": true,
			"input_price":        input.InputPrice,
			"output_price":       input.OutputPrice,
			"price_unit":         unit,
			"currency":           BillingCurrencyCodeYYC,
			"updated_at":         now,
		}).Error; err != nil {
			return err
		}
		if err := tx.Where("\"group\" = ? AND model = ?", groupID, modelName).Delete(&GroupModelPriceComponent{}).Error; err != nil {
			return err
		}
		rows := make([]GroupModelPriceComponent, 0, len(components))
		for _, component := range components {
			windowJSON := ""
			if component.PriceWindow != nil {
				encoded, err := json.Marshal(component.PriceWindow)
				if err != nil {
					return err
				}
				windowJSON = string(encoded)
			}
			rows = append(rows, GroupModelPriceComponent{
				Group: groupID, Model: modelName, Component: component.Component, Condition: component.Condition,
				InputPrice: component.InputPrice, OutputPrice: component.OutputPrice,
				PriceUnit: component.PriceUnit, Currency: BillingCurrencyCodeYYC, PriceWindowJSON: windowJSON,
				EffectiveFrom: component.EffectiveFrom, EffectiveUntil: component.EffectiveUntil,
				SortOrder: component.SortOrder, UpdatedAt: now,
			})
		}
		if len(rows) > 0 {
			return tx.Create(&rows).Error
		}
		return nil
	})
}

func validateGroupModelPriceComponent(component ProviderModelPriceComponentDetail) error {
	componentType := strings.TrimSpace(strings.ToLower(component.Component))
	switch componentType {
	case ProviderModelPriceComponentText,
		ProviderModelPriceComponentTextCacheRead,
		ProviderModelPriceComponentTextCacheWrite,
		ProviderModelPriceComponentImageGeneration,
		ProviderModelPriceComponentAudioInput,
		ProviderModelPriceComponentAudioOutput,
		ProviderModelPriceComponentVideoGeneration:
	default:
		return fmt.Errorf("unsupported component type %q", componentType)
	}
	if component.PriceWindow != nil || strings.TrimSpace(component.EffectiveFrom) != "" || strings.TrimSpace(component.EffectiveUntil) != "" {
		return fmt.Errorf("time windows and effective dates belong to supplier cost pricing")
	}
	if err := validateProviderPriceCondition(component.Condition); err != nil {
		return err
	}
	allowed := map[string]struct{}{}
	add := func(keys ...string) {
		for _, key := range keys {
			allowed[key] = struct{}{}
		}
	}
	switch componentType {
	case ProviderModelPriceComponentText:
		add("endpoint", "mode", "input_type", "prompt_tokens", "completion_tokens")
	case ProviderModelPriceComponentTextCacheRead, ProviderModelPriceComponentTextCacheWrite:
		add("mode", "input_type", "prompt_tokens")
	case ProviderModelPriceComponentImageGeneration:
		add("size", "quality")
	case ProviderModelPriceComponentVideoGeneration:
		add("size", "quality", "resolution")
	}
	for _, rawPart := range strings.Split(strings.TrimSpace(component.Condition), ";") {
		part := strings.TrimSpace(rawPart)
		if part == "" {
			continue
		}
		pair := strings.SplitN(part, "=", 2)
		if len(pair) != 2 {
			return fmt.Errorf("condition %q must use key=value pairs", part)
		}
		key := strings.ToLower(strings.TrimSpace(pair[0]))
		if baseKey, _, ok := splitProviderPriceComponentNumericConditionKey(key); ok {
			key = baseKey
		}
		if _, ok := allowed[key]; !ok {
			return fmt.Errorf("condition attribute %q is not available for group pricing", key)
		}
	}
	return nil
}

func validGroupModelPriceUnit(unit string) bool {
	switch strings.TrimSpace(strings.ToLower(unit)) {
	case ProviderPriceUnitPer1MTokens, ProviderPriceUnitPer1KChars, ProviderPriceUnitPerImage,
		ProviderPriceUnitPerVideo, ProviderPriceUnitPerMinute, ProviderPriceUnitPerSecond,
		ProviderPriceUnitPerRequest, ProviderPriceUnitPerTask:
		return true
	default:
		return false
	}
}
