package channel

import (
	"fmt"
	"strings"

	"github.com/yeying-community/router/internal/admin/model"
)

func validateNewPriceUnit(unit string) error {
	if strings.EqualFold(strings.TrimSpace(unit), model.ProviderPriceUnitPer1KTokens) {
		return fmt.Errorf("Token 价格请使用 per_1m_tokens，输入和输出单价需换算为每百万 Token")
	}
	return nil
}

func validateNewPriceComponents(rows []model.ProviderModelPriceComponentDetail) error {
	for _, row := range rows {
		if err := validateNewPriceUnit(row.PriceUnit); err != nil {
			return err
		}
		if err := model.ValidateProviderPriceComponent(row); err != nil {
			return err
		}
	}
	return nil
}

func validateNewChannelPriceComponents(rows []model.ProviderModelPriceComponentDetail) error {
	for _, row := range rows {
		if row.PriceWindow != nil || strings.TrimSpace(row.EffectiveFrom) != "" || strings.TrimSpace(row.EffectiveUntil) != "" {
			return fmt.Errorf("渠道价格不能设置供应商地区、时段或有效日期")
		}
		if err := validateNewPriceUnit(row.PriceUnit); err != nil {
			return err
		}
	}
	return nil
}

func validateNewProviderPrices(rows []model.ProviderModelDetail) error {
	for _, row := range rows {
		if err := validateNewPriceUnit(row.PriceUnit); err != nil {
			return err
		}
		if err := validateNewPriceComponents(row.PriceComponents); err != nil {
			return err
		}
	}
	return model.ValidateProviderModelPriceComponents(rows)
}

func validateNewChannelPrices(rows []model.ChannelModel) error {
	for _, row := range rows {
		if err := validateNewPriceUnit(row.PriceUnit); err != nil {
			return err
		}
		if err := validateNewChannelPriceComponents(row.PriceComponents); err != nil {
			return err
		}
	}
	return nil
}
