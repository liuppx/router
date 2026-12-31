package presenter

import (
	"encoding/json"
	"strings"

	"github.com/yeying-community/router/internal/admin/model"
)

type User struct {
	*model.User
	BalanceAmount     int64  `json:"balance_amount"`
	ActivePackageName string `json:"active_package_name,omitempty"`
}

func NewUser(user *model.User) *User {
	if user == nil {
		return nil
	}
	return &User{
		User:          user,
		BalanceAmount: 0,
	}
}

func NewUsers(users []*model.User) []*User {
	items := make([]*User, 0, len(users))
	for _, user := range users {
		items = append(items, NewUser(user))
	}
	return items
}

type AdminToken struct {
	*model.Token
	Username string `json:"username"`
}

// NewAdminTokens adds owner names to tokens for the site-wide administration list.
func NewAdminTokens(tokens []*model.Token, nameByID map[string]string) []*AdminToken {
	items := make([]*AdminToken, 0, len(tokens))
	for _, token := range tokens {
		username := ""
		if token != nil {
			username = nameByID[token.UserId]
		}
		items = append(items, &AdminToken{
			Token:    token,
			Username: username,
		})
	}
	return items
}

type Redemption struct {
	*model.Redemption
	CreditAmount        int64 `json:"credit_amount"`
	DisplayCreditAmount int64 `json:"display_credit_amount"`
}

func NewRedemption(redemption *model.Redemption) *Redemption {
	if redemption == nil {
		return nil
	}
	// PostgreSQL CHAR identifiers are space-padded. Keep URLs and
	// client-side identity comparisons independent of the storage width.
	row := *redemption
	row.Id = strings.TrimSpace(row.Id)
	row.UserId = strings.TrimSpace(row.UserId)
	row.RedeemedByUserId = strings.TrimSpace(row.RedeemedByUserId)
	row.EntitlementProductID = strings.TrimSpace(row.EntitlementProductID)
	row.GroupID = strings.TrimSpace(row.GroupID)
	row.GroupIDSnapshot = strings.TrimSpace(row.GroupIDSnapshot)
	creditAmount, _ := redemption.QuotaAmountSnapshotInt64()
	displayCreditAmount, _ := redemption.DisplayCreditAmount()
	return &Redemption{
		Redemption:          &row,
		CreditAmount:        creditAmount,
		DisplayCreditAmount: displayCreditAmount,
	}
}

func NewRedemptions(redemptions []*model.Redemption) []*Redemption {
	items := make([]*Redemption, 0, len(redemptions))
	for _, redemption := range redemptions {
		items = append(items, NewRedemption(redemption))
	}
	return items
}

type TopupOrder struct {
	*model.TopupOrder
	DisplayCreditAmount int64 `json:"display_credit_amount"`
}

func NewTopupOrder(order *model.TopupOrder) (*TopupOrder, error) {
	if order == nil {
		return nil, nil
	}
	displayCreditAmount, err := order.DisplayCreditAmount()
	if err != nil {
		return nil, err
	}
	view := *order
	view.RedirectURL = order.PaymentLink()
	return &TopupOrder{TopupOrder: &view, DisplayCreditAmount: displayCreditAmount}, nil
}

func NewTopupOrders(orders []model.TopupOrder) ([]*TopupOrder, error) {
	items := make([]*TopupOrder, 0, len(orders))
	for i := range orders {
		item, err := NewTopupOrder(&orders[i])
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, nil
}

type PlatformChannel struct {
	*model.PlatformChannel
}

func NewChannel(channel *model.PlatformChannel) *PlatformChannel {
	if channel == nil {
		return nil
	}
	channel.DefaultModelListURL = channel.ResolveDefaultModelListURL()
	channel.ModelListURL = channel.ResolveModelListURL()
	return &PlatformChannel{PlatformChannel: channel}
}

type Group struct {
	Id          string                   `json:"id"`
	Name        string                   `json:"name"`
	Description string                   `json:"description"`
	Source      string                   `json:"source"`
	Enabled     bool                     `json:"enabled"`
	SortOrder   int                      `json:"sort_order"`
	CreatedAt   int64                    `json:"created_at"`
	UpdatedAt   int64                    `json:"updated_at"`
	Channels    []model.GroupChannelItem `json:"channels,omitempty"`
}

func NewGroup(group *model.GroupCatalog) *Group {
	if group == nil {
		return nil
	}
	return &Group{
		Id:          strings.TrimSpace(group.Id),
		Name:        strings.TrimSpace(group.Name),
		Description: strings.TrimSpace(group.Description),
		Source:      strings.TrimSpace(group.Source),
		Enabled:     group.Enabled,
		SortOrder:   group.SortOrder,
		CreatedAt:   group.CreatedAt,
		UpdatedAt:   group.UpdatedAt,
		Channels:    group.Channels,
	}
}

func NewGroups(groups []model.GroupCatalog) []*Group {
	items := make([]*Group, 0, len(groups))
	for i := range groups {
		group := groups[i]
		items = append(items, NewGroup(&group))
	}
	return items
}

type GroupDailyQuotaSnapshot struct {
	model.GroupDailyQuotaSnapshot
	GroupName string `json:"group_name,omitempty"`
}

func NewGroupDailyQuotaSnapshot(snapshot model.GroupDailyQuotaSnapshot, groupName string) GroupDailyQuotaSnapshot {
	return GroupDailyQuotaSnapshot{
		GroupDailyQuotaSnapshot: snapshot,
		GroupName:               strings.TrimSpace(groupName),
	}
}

type Log struct {
	*model.Log
	RoutingSummary *PublicRoutingSummary `json:"routing_summary,omitempty"`
}

// PublicRoutingSummary is deliberately limited to the calling user's own
// source choice and settlement outcome. It never contains community channel
// IDs, candidate lists, endpoint topology, or upstream error bodies.
type PublicRoutingSummary struct {
	SourcePolicy        string `json:"source_policy,omitempty"`
	InitialSource       string `json:"initial_source,omitempty"`
	ActualSource        string `json:"actual_source,omitempty"`
	PersonalChannelName string `json:"personal_provider_name,omitempty"`
	FallbackCount       int    `json:"fallback_count"`
}

func NewLog(row *model.Log) *Log {
	if row == nil {
		return nil
	}
	return &Log{Log: row}
}

func NewLogs(rows []*model.Log) []*Log {
	items := make([]*Log, 0, len(rows))
	for _, row := range rows {
		items = append(items, NewLog(row))
	}
	return items
}

// NewPublicLog omits operational routing topology from a user's own request log.
func NewPublicLog(row *model.Log) *Log {
	if row == nil {
		return nil
	}
	copy := *row
	copy.RouteDecision = ""
	copy.FallbackAttempts = ""
	view := NewLog(&copy)
	view.RoutingSummary = newPublicRoutingSummary(row)
	return view
}

func newPublicRoutingSummary(row *model.Log) *PublicRoutingSummary {
	if row == nil {
		return nil
	}
	summary := &PublicRoutingSummary{
		ActualSource:        strings.TrimSpace(row.UpstreamSource),
		PersonalChannelName: strings.TrimSpace(row.PersonalChannelName),
		FallbackCount:       row.FallbackCount,
	}
	var decision struct {
		Source       string `json:"source"`
		SourcePolicy string `json:"source_policy"`
	}
	if raw := strings.TrimSpace(row.RouteDecision); raw != "" && json.Unmarshal([]byte(raw), &decision) == nil {
		summary.SourcePolicy = strings.TrimSpace(decision.SourcePolicy)
		switch strings.TrimSpace(decision.Source) {
		case "personal_provider", "personal_provider_fallback":
			summary.InitialSource = model.PersonalChannelSourceType
		default:
			summary.InitialSource = "community_package"
		}
	}
	if summary.FallbackCount == 0 && summary.ActualSource != "" {
		// A direct request has no source transition. This also keeps summaries
		// accurate for pinned or explicitly selected channels, whose internal
		// decision source is not a user-facing supply category.
		summary.InitialSource = summary.ActualSource
	}
	if summary.ActualSource == "" && summary.InitialSource == "" && summary.FallbackCount == 0 {
		return nil
	}
	return summary
}

func NewPublicLogs(rows []*model.Log) []*Log {
	items := make([]*Log, 0, len(rows))
	for _, row := range rows {
		items = append(items, NewPublicLog(row))
	}
	return items
}
