package model

const (
	GroupModelPriceComponentsTableName = "group_model_price_components"
)

type GroupModelPriceComponent struct {
	Group           string  `json:"group" gorm:"primaryKey;type:varchar(32);autoIncrement:false"`
	Model           string  `json:"model" gorm:"primaryKey;type:varchar(255);autoIncrement:false"`
	Component       string  `json:"component" gorm:"primaryKey;type:varchar(64)"`
	Condition       string  `json:"condition" gorm:"primaryKey;type:varchar(255);default:''"`
	InputPrice      float64 `json:"input_price" gorm:"type:double precision;not null;default:0"`
	OutputPrice     float64 `json:"output_price" gorm:"type:double precision;not null;default:0"`
	PriceUnit       string  `json:"price_unit" gorm:"type:varchar(64);not null;default:'per_1m_tokens'"`
	Currency        string  `json:"currency" gorm:"type:varchar(16);not null;default:'YYC'"`
	PriceWindowJSON string  `json:"-" gorm:"column:price_window_json;type:text;not null;default:''"`
	EffectiveFrom   string  `json:"effective_from,omitempty" gorm:"type:varchar(10);not null;default:''"`
	EffectiveUntil  string  `json:"effective_until,omitempty" gorm:"type:varchar(10);not null;default:''"`
	SortOrder       int     `json:"sort_order" gorm:"not null;default:0"`
	UpdatedAt       int64   `json:"updated_at" gorm:"bigint;not null;default:0"`
}

func (GroupModelPriceComponent) TableName() string {
	return GroupModelPriceComponentsTableName
}
