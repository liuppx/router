package controller

import adminmodel "github.com/yeying-community/router/internal/admin/model"

func resolveRequestBillingPricing(groupID string, modelName string, channelID string, personalChannelID string, communityOfferID string, channelProtocol int, channelModels []adminmodel.ChannelModel) (adminmodel.ResolvedModelPricing, error) {
	if personalChannelID != "" || communityOfferID != "" || adminmodel.IsPersonalChannelCandidateID(channelID) {
		return adminmodel.ResolveChannelModelPricing(channelProtocol, channelModels, modelName)
	}
	return adminmodel.ResolveGroupModelPricingWithDB(adminmodel.DB, groupID, modelName)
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
