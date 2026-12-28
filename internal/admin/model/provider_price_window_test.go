package model

import (
	"testing"
)

type providerPriceComponentBeforeWindow struct {
	Provider    string  `gorm:"primaryKey;type:varchar(64)"`
	Model       string  `gorm:"primaryKey;type:varchar(255)"`
	Component   string  `gorm:"primaryKey;type:varchar(64)"`
	Condition   string  `gorm:"primaryKey;type:varchar(255);default:''"`
	InputPrice  float64 `gorm:"type:double precision;default:0"`
	OutputPrice float64 `gorm:"type:double precision;default:0"`
	PriceUnit   string  `gorm:"type:varchar(64);default:'per_1m_tokens'"`
	Currency    string  `gorm:"type:varchar(16);default:'USD'"`
	Source      string  `gorm:"type:varchar(32);default:'manual'"`
	SourceURL   string  `gorm:"type:text;default:''"`
	SortOrder   int     `gorm:"type:int;default:0"`
	UpdatedAt   int64   `gorm:"bigint"`
}

func (providerPriceComponentBeforeWindow) TableName() string {
	return ProviderModelPriceComponentsTableName
}

func TestValidateProviderPriceComponentPriceWindow(t *testing.T) {
	testCases := []struct {
		name      string
		component ProviderModelPriceComponentDetail
		wantError bool
	}{
		{
			name: "valid overnight peak window",
			component: ProviderModelPriceComponentDetail{
				Component: "text",
				Condition: "region=cn-east;time_window=peak",
				PriceWindow: &ProviderPriceWindow{
					TimeZone:   "Asia/Shanghai",
					Start:      "22:30",
					End:        "02:00",
					DaysOfWeek: []string{"sat", "mon"},
				},
				EffectiveFrom:  "2026-12-01",
				EffectiveUntil: "2027-01-01",
			},
		},
		{
			name: "time window condition without schedule boundary is allowed",
			component: ProviderModelPriceComponentDetail{
				Component: "text",
				Condition: "region=cn-east;time_window=off_peak",
			},
		},
		{
			name: "unknown time window is rejected",
			component: ProviderModelPriceComponentDetail{
				Component: "text",
				Condition: "time_window=shoulder",
			},
			wantError: true,
		},
		{
			name: "empty region is rejected",
			component: ProviderModelPriceComponentDetail{
				Component: "text",
				Condition: "region=;time_window=peak",
			},
			wantError: true,
		},
		{
			name: "duplicate time window is rejected",
			component: ProviderModelPriceComponentDetail{
				Component: "text",
				Condition: "time_window=peak;time_window=off_peak",
			},
			wantError: true,
		},
		{
			name: "window requires time_window condition",
			component: ProviderModelPriceComponentDetail{
				Component:   "text",
				Condition:   "region=cn-east",
				PriceWindow: &ProviderPriceWindow{TimeZone: "Asia/Shanghai", Start: "08:00", End: "18:00"},
			},
			wantError: true,
		},
		{
			name: "window requires IANA timezone",
			component: ProviderModelPriceComponentDetail{
				Component:   "text",
				Condition:   "time_window=peak",
				PriceWindow: &ProviderPriceWindow{TimeZone: "PST", Start: "08:00", End: "18:00"},
			},
			wantError: true,
		},
		{
			name: "window rejects equal bounds",
			component: ProviderModelPriceComponentDetail{
				Component:   "text",
				Condition:   "time_window=peak",
				PriceWindow: &ProviderPriceWindow{TimeZone: "Asia/Shanghai", Start: "08:00", End: "08:00"},
			},
			wantError: true,
		},
		{
			name: "window rejects unknown weekday",
			component: ProviderModelPriceComponentDetail{
				Component:   "text",
				Condition:   "time_window=peak",
				PriceWindow: &ProviderPriceWindow{TimeZone: "Asia/Shanghai", Start: "08:00", End: "18:00", DaysOfWeek: []string{"funday"}},
			},
			wantError: true,
		},
		{
			name: "effective dates must use ISO date format",
			component: ProviderModelPriceComponentDetail{
				Component:     "text",
				Condition:     "region=cn-east",
				EffectiveFrom: "2026/12/01",
			},
			wantError: true,
		},
		{
			name: "effective range must be increasing",
			component: ProviderModelPriceComponentDetail{
				Component:      "text",
				Condition:      "region=cn-east",
				EffectiveFrom:  "2026-12-01",
				EffectiveUntil: "2026-12-01",
			},
			wantError: true,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			err := ValidateProviderPriceComponent(testCase.component)
			if (err != nil) != testCase.wantError {
				t.Fatalf("ValidateProviderPriceComponent() error = %v, wantError %t", err, testCase.wantError)
			}
		})
	}
}

func TestNormalizeProviderPriceWindow(t *testing.T) {
	got := NormalizeProviderPriceWindow(&ProviderPriceWindow{
		TimeZone:   " Asia/Shanghai ",
		Start:      " 22:30 ",
		End:        " 02:00 ",
		DaysOfWeek: []string{"sat", " MON ", "sat"},
	})
	if got.TimeZone != "Asia/Shanghai" || got.Start != "22:30" || got.End != "02:00" {
		t.Fatalf("normalized window = %#v", got)
	}
	if len(got.DaysOfWeek) != 2 || got.DaysOfWeek[0] != "mon" || got.DaysOfWeek[1] != "sat" {
		t.Fatalf("normalized days = %#v", got.DaysOfWeek)
	}
}

func TestProviderPriceComponentConditionsMatchRegionAndTimeWindow(t *testing.T) {
	condition := "region=US-East;time_window=peak;endpoint=/v1/responses"
	attrs := map[string]string{"region": "us-east", "time_window": "PEAK", "endpoint": "/v1/responses"}
	if !providerPriceComponentMatches(condition, attrs) {
		t.Fatal("provider price region and time-window condition did not match case-insensitively")
	}
	attrs["time_window"] = "off_peak"
	if providerPriceComponentMatches(condition, attrs) {
		t.Fatal("provider price condition matched the wrong time window")
	}
}

func TestProviderPriceWindowMigrationAddsColumnsAndPreservesRows(t *testing.T) {
	db := newProviderMigrationTestDB(t)
	if err := db.AutoMigrate(&providerPriceComponentBeforeWindow{}); err != nil {
		t.Fatalf("create previous provider price component schema: %v", err)
	}
	legacy := providerPriceComponentBeforeWindow{
		Provider: "openai", Model: "gpt-5.5", Component: ProviderModelPriceComponentText,
		Condition: "region=us-east", InputPrice: 1, PriceUnit: ProviderPriceUnitPer1MTokens,
	}
	if err := db.Create(&legacy).Error; err != nil {
		t.Fatalf("insert existing provider price component: %v", err)
	}
	var migration *versionedMigration
	for _, candidate := range mainVersionedMigrations() {
		if candidate.Version == "202612281200_provider_price_time_windows" {
			current := candidate
			migration = &current
			break
		}
	}
	if migration == nil {
		t.Fatal("provider price window schema migration is not registered")
	}
	for range 2 {
		if err := migration.Up(db); err != nil {
			t.Fatalf("apply provider price window schema migration: %v", err)
		}
	}
	for _, column := range []string{"price_window_json", "effective_from", "effective_until"} {
		if !db.Migrator().HasColumn(&ProviderModelPriceComponent{}, column) {
			t.Errorf("provider price component column %q was not added", column)
		}
	}
	var stored ProviderModelPriceComponent
	if err := db.First(&stored, "provider = ? AND model = ? AND component = ? AND condition = ?", "openai", "gpt-5.5", ProviderModelPriceComponentText, "region=us-east").Error; err != nil {
		t.Fatalf("load existing provider price component: %v", err)
	}
	if stored.InputPrice != 1 || stored.PriceWindowJSON != "" || stored.EffectiveFrom != "" || stored.EffectiveUntil != "" {
		t.Fatalf("existing provider price row after migration = %#v", stored)
	}
}
