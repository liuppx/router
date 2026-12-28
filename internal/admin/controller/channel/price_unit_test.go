package channel

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/yeying-community/router/internal/admin/model"
)

func TestNewPriceUnitsRejectLegacyNestedPrices(t *testing.T) {
	for _, unit := range []string{model.ProviderPriceUnitPer1MTokens, model.ProviderPriceUnitPer1KChars, model.ProviderPriceUnitPerImage, ""} {
		if err := validateNewPriceUnit(unit); err != nil {
			t.Fatalf("unit=%q err=%v", unit, err)
		}
	}
	for _, unit := range []string{model.ProviderPriceUnitPer1KTokens, " PER_1K_TOKENS "} {
		if validateNewPriceUnit(unit) == nil {
			t.Fatalf("accepted unit %q", unit)
		}
		components := []model.ProviderModelPriceComponentDetail{{PriceUnit: unit}}
		if validateNewProviderPrices([]model.ProviderModelDetail{{PriceComponents: components}}) == nil {
			t.Fatal("accepted nested provider price")
		}
		if validateNewChannelPrices([]model.ChannelModel{{PriceComponents: components}}) == nil {
			t.Fatal("accepted nested channel price")
		}
	}
}

func TestProviderPriceWindowIsAcceptedOnlyForProviderCatalog(t *testing.T) {
	component := model.ProviderModelPriceComponentDetail{
		Component: model.ProviderModelPriceComponentText,
		Condition: "region=us-east;time_window=peak",
		PriceWindow: &model.ProviderPriceWindow{
			TimeZone: "America/New_York",
			Start:    "16:00",
			End:      "20:00",
		},
		EffectiveFrom: "2026-12-01",
	}
	if err := validateNewProviderPrices([]model.ProviderModelDetail{{Model: "gpt-6.3", PriceComponents: []model.ProviderModelPriceComponentDetail{component}}}); err != nil {
		t.Fatalf("provider price window validation failed: %v", err)
	}
	if err := validateNewChannelPrices([]model.ChannelModel{{Model: "gpt-6.3", PriceComponents: []model.ProviderModelPriceComponentDetail{component}}}); err == nil || !strings.Contains(err.Error(), "供应商地区、时段") {
		t.Fatalf("channel accepted provider price window, error=%v", err)
	}
	component.PriceWindow.TimeZone = "Not/AZone"
	if err := validateNewProviderPrices([]model.ProviderModelDetail{{Model: "gpt-6.3", PriceComponents: []model.ProviderModelPriceComponentDetail{component}}}); err == nil || !strings.Contains(err.Error(), "IANA") {
		t.Fatalf("provider accepted invalid timezone, error=%v", err)
	}
}

func TestProviderPriceConditionsRejectConflictingMetadata(t *testing.T) {
	rows := []model.ProviderModelDetail{{
		Model: "gpt-6.3",
		PriceComponents: []model.ProviderModelPriceComponentDetail{
			{
				Component: model.ProviderModelPriceComponentText,
				Condition: "region=us-east;time_window=peak",
				PriceWindow: &model.ProviderPriceWindow{
					TimeZone: "America/New_York",
					Start:    "16:00",
					End:      "20:00",
				},
			},
			{
				Component: model.ProviderModelPriceComponentText,
				Condition: "region=us-east;time_window=peak",
				PriceWindow: &model.ProviderPriceWindow{
					TimeZone: "America/Los_Angeles",
					Start:    "16:00",
					End:      "20:00",
				},
			},
		},
	}}
	if err := validateNewProviderPrices(rows); err == nil || !strings.Contains(err.Error(), "conflicting") {
		t.Fatalf("conflicting provider time-window metadata error=%v", err)
	}
}

func TestChannelWriteAPIsRejectLegacyPricesBeforeDatabaseAccess(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, nested := range []bool{false, true} {
		for _, operation := range []string{"create", "update", "models"} {
			name := operation
			if nested {
				name += "/component"
			}
			t.Run(name, func(t *testing.T) {
				// No database is installed. Rejection must precede all persistence and reads.
				oldDB := model.DB
				model.DB = nil
				t.Cleanup(func() { model.DB = oldDB })
				row := model.ChannelModel{Model: "gpt-5.4", PriceUnit: model.ProviderPriceUnitPer1KTokens}
				if nested {
					row.PriceUnit = model.ProviderPriceUnitPer1MTokens
					row.PriceComponents = []model.ProviderModelPriceComponentDetail{{PriceUnit: model.ProviderPriceUnitPer1KTokens}}
				}
				payload, _ := json.Marshal(map[string]any{"id": "target", "channel_models": []model.ChannelModel{row}})
				recorder := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(recorder)
				c.Params = gin.Params{{Key: "id", Value: "target"}}
				c.Request = httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(payload))
				c.Request.Header.Set("Content-Type", "application/json")
				switch operation {
				case "create":
					AddChannel(c)
				case "update":
					UpdateChannel(c)
				case "models":
					UpdateChannelModels(c)
				}
				var body struct {
					Success bool   `json:"success"`
					Message string `json:"message"`
				}
				if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
					t.Fatal(err)
				}
				if body.Success || !strings.Contains(body.Message, "per_1m_tokens") {
					t.Fatalf("response=%s", recorder.Body.String())
				}
			})
		}
	}
}

func TestProviderWriteAPIsRejectLegacyBeforeDatabaseAccess(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, operation := range []string{"create", "update", "append"} {
		t.Run(operation, func(t *testing.T) {
			original := model.DB
			model.DB = nil
			t.Cleanup(func() { model.DB = original })
			var payload []byte
			if operation == "append" {
				payload = []byte(`{"model":"gpt-5.4","price_unit":"per_1k_tokens"}`)
			} else {
				payload = []byte(`{"id":"openai","model_details":[{"model":"gpt-5.4","price_components":[{"component":"text_cache_read","price_unit":"per_1k_tokens"}]}]}`)
			}
			recorder := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(recorder)
			c.Params = gin.Params{{Key: "id", Value: "openai"}}
			c.Request = httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(payload))
			c.Request.Header.Set("Content-Type", "application/json")
			switch operation {
			case "create":
				CreateProvider(c)
			case "update":
				UpdateProvider(c)
			case "append":
				AppendProviderModel(c)
			}
			if !strings.Contains(recorder.Body.String(), "per_1m_tokens") {
				t.Fatalf("response=%s", recorder.Body.String())
			}
		})
	}
}
