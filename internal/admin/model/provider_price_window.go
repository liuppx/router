package model

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
	_ "time/tzdata"
)

// ProviderPriceWindow describes a recurring upstream price window in the
// provider's local time. Region and window names remain in the component's
// condition so existing condition identity and provider catalog snapshots
// stay stable.
type ProviderPriceWindow struct {
	TimeZone   string   `json:"time_zone"`
	Start      string   `json:"start"`
	End        string   `json:"end"`
	DaysOfWeek []string `json:"days_of_week,omitempty"`
}

var providerPriceWindowDays = []string{"mon", "tue", "wed", "thu", "fri", "sat", "sun"}

func NormalizeProviderPriceWindow(window *ProviderPriceWindow) *ProviderPriceWindow {
	if window == nil {
		return nil
	}
	result := &ProviderPriceWindow{
		TimeZone: strings.TrimSpace(window.TimeZone),
		Start:    strings.TrimSpace(window.Start),
		End:      strings.TrimSpace(window.End),
	}
	seen := make(map[string]struct{}, len(window.DaysOfWeek))
	for _, rawDay := range window.DaysOfWeek {
		day := strings.ToLower(strings.TrimSpace(rawDay))
		if day == "" {
			continue
		}
		if _, ok := seen[day]; ok {
			continue
		}
		seen[day] = struct{}{}
		result.DaysOfWeek = append(result.DaysOfWeek, day)
	}
	sort.Slice(result.DaysOfWeek, func(i, j int) bool {
		return providerPriceWindowDayIndex(result.DaysOfWeek[i]) < providerPriceWindowDayIndex(result.DaysOfWeek[j])
	})
	return result
}

func ValidateProviderPriceComponent(component ProviderModelPriceComponentDetail) error {
	if err := validateProviderPriceCondition(component.Condition); err != nil {
		return err
	}
	effectiveFrom := strings.TrimSpace(component.EffectiveFrom)
	effectiveUntil := strings.TrimSpace(component.EffectiveUntil)
	var fromDate time.Time
	var untilDate time.Time
	if effectiveFrom != "" {
		parsed, err := time.Parse("2006-01-02", effectiveFrom)
		if err != nil {
			return fmt.Errorf("effective_from must use YYYY-MM-DD")
		}
		fromDate = parsed
	}
	if effectiveUntil != "" {
		parsed, err := time.Parse("2006-01-02", effectiveUntil)
		if err != nil {
			return fmt.Errorf("effective_until must use YYYY-MM-DD")
		}
		untilDate = parsed
	}
	if !fromDate.IsZero() && !untilDate.IsZero() && !untilDate.After(fromDate) {
		return fmt.Errorf("effective_until must be after effective_from")
	}
	window := NormalizeProviderPriceWindow(component.PriceWindow)
	if window == nil {
		return nil
	}
	if strings.TrimSpace(window.TimeZone) == "" {
		return fmt.Errorf("price window time_zone is required")
	}
	if window.TimeZone != "UTC" && !strings.Contains(window.TimeZone, "/") {
		return fmt.Errorf("price window time_zone must use an IANA zone name such as Asia/Shanghai")
	}
	if _, err := time.LoadLocation(window.TimeZone); err != nil {
		return fmt.Errorf("price window time_zone %q is not a valid IANA time zone", window.TimeZone)
	}
	if _, err := time.Parse("15:04", window.Start); err != nil {
		return fmt.Errorf("price window start must use HH:mm local time")
	}
	if _, err := time.Parse("15:04", window.End); err != nil {
		return fmt.Errorf("price window end must use HH:mm local time")
	}
	if window.Start == window.End {
		return fmt.Errorf("price window start and end must differ")
	}
	if _, ok := providerPriceConditionAttribute(component.Condition, "time_window"); !ok {
		return fmt.Errorf("price window requires a time_window condition")
	}
	for _, day := range window.DaysOfWeek {
		if providerPriceWindowDayIndex(day) < 0 {
			return fmt.Errorf("price window day %q must be one of mon, tue, wed, thu, fri, sat or sun", day)
		}
	}
	return nil
}

func validateProviderPriceCondition(condition string) error {
	seen := make(map[string]struct{}, 2)
	for _, part := range strings.Split(condition, ";") {
		pair := strings.SplitN(strings.TrimSpace(part), "=", 2)
		if len(pair) != 2 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(pair[0]))
		value := strings.TrimSpace(pair[1])
		switch key {
		case "region":
			if _, exists := seen[key]; exists {
				return fmt.Errorf("provider price condition must not repeat region")
			}
			seen[key] = struct{}{}
			if value == "" {
				return fmt.Errorf("provider price region must not be empty")
			}
		case "time_window":
			if _, exists := seen[key]; exists {
				return fmt.Errorf("provider price condition must not repeat time_window")
			}
			seen[key] = struct{}{}
			normalized := strings.ToLower(value)
			if normalized != "peak" && normalized != "off_peak" {
				return fmt.Errorf("provider price time_window must be peak or off_peak")
			}
		}
	}
	return nil
}

func ValidateProviderModelPriceComponents(details []ProviderModelDetail) error {
	for _, detail := range details {
		seen := make(map[string]string, len(detail.PriceComponents))
		for _, component := range detail.PriceComponents {
			if err := ValidateProviderPriceComponent(component); err != nil {
				return fmt.Errorf("model %s: %w", detail.Model, err)
			}
			key := strings.TrimSpace(strings.ToLower(component.Component)) + "\x00" + strings.TrimSpace(component.Condition)
			metadata, err := json.Marshal(struct {
				Window        *ProviderPriceWindow `json:"window"`
				EffectiveFrom string               `json:"effective_from"`
				EffectiveTo   string               `json:"effective_until"`
			}{
				Window:        NormalizeProviderPriceWindow(component.PriceWindow),
				EffectiveFrom: strings.TrimSpace(component.EffectiveFrom),
				EffectiveTo:   strings.TrimSpace(component.EffectiveUntil),
			})
			if err != nil {
				return fmt.Errorf("model %s component %s: serialize price metadata: %w", detail.Model, component.Component, err)
			}
			if previous, exists := seen[key]; exists && previous != string(metadata) {
				return fmt.Errorf("model %s component %s condition %q has conflicting regional or time-window metadata", detail.Model, component.Component, component.Condition)
			}
			seen[key] = string(metadata)
		}
	}
	return nil
}

func providerPriceWindowDayIndex(day string) int {
	for index, candidate := range providerPriceWindowDays {
		if day == candidate {
			return index
		}
	}
	return -1
}

func providerPriceConditionAttribute(condition string, wanted string) (string, bool) {
	for _, part := range strings.Split(condition, ";") {
		pair := strings.SplitN(strings.TrimSpace(part), "=", 2)
		if len(pair) != 2 || !strings.EqualFold(strings.TrimSpace(pair[0]), wanted) {
			continue
		}
		value := strings.TrimSpace(pair[1])
		return value, value != ""
	}
	return "", false
}

func MarshalProviderPriceWindow(window *ProviderPriceWindow) (string, error) {
	if window == nil {
		return "", nil
	}
	normalized := NormalizeProviderPriceWindow(window)
	if err := ValidateProviderPriceComponent(ProviderModelPriceComponentDetail{
		Component:   ProviderModelPriceComponentText,
		Condition:   "time_window=peak",
		PriceWindow: normalized,
	}); err != nil {
		return "", err
	}
	data, err := json.Marshal(normalized)
	if err != nil {
		return "", fmt.Errorf("marshal provider price window: %w", err)
	}
	return string(data), nil
}

func ParseProviderPriceWindow(raw string) (*ProviderPriceWindow, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	var window ProviderPriceWindow
	if err := json.Unmarshal([]byte(raw), &window); err != nil {
		return nil, fmt.Errorf("parse provider price window: %w", err)
	}
	normalized := NormalizeProviderPriceWindow(&window)
	if err := ValidateProviderPriceComponent(ProviderModelPriceComponentDetail{
		Component:   ProviderModelPriceComponentText,
		Condition:   "time_window=peak",
		PriceWindow: normalized,
	}); err != nil {
		return nil, err
	}
	return normalized, nil
}
