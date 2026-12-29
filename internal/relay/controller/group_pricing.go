package controller

import (
	adminmodel "github.com/yeying-community/router/internal/admin/model"
	"github.com/yeying-community/router/internal/relay/meta"
)

// A platform price belongs to the public model within the selected group.
// Mapping to another provider or failing over must not change that price.
func resolveMappedRequestBillingPricing(m *meta.Meta) (adminmodel.ResolvedModelPricing, error) {
	return resolveRequestBillingPricing(m, m.OriginModelName, m.ActualModelName)
}

func resolveRequestBillingPricing(m *meta.Meta, groupModel, channelModel string) (adminmodel.ResolvedModelPricing, error) {
	if m.PersonalChannelID != "" || m.CommunityOfferID != "" || adminmodel.IsPersonalChannelCandidateID(m.ChannelId) {
		return adminmodel.ResolveChannelModelPricing(m.ChannelProtocol, m.ChannelModelConfigs, channelModel)
	}
	return adminmodel.ResolveGroupModelPricingWithDB(adminmodel.DB, m.Group, groupModel)
}

func groupServiceBillingRatio() adminmodel.BillingRatioBreakdown {
	return adminmodel.BillingRatioBreakdown{
		GroupChannelRatio: 1,
		ModelChannelRatio: 1,
		EffectiveRatio:    1,
	}
}

func requestServiceBillingRatio(channelID string, personalChannelID string) adminmodel.BillingRatioBreakdown {
	if personalChannelID != "" || adminmodel.IsPersonalChannelCandidateID(channelID) {
		return adminmodel.BillingRatioBreakdown{}
	}
	return groupServiceBillingRatio()
}
