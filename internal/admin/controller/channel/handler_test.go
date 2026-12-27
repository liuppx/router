package channel

import (
	"encoding/json"
	"testing"

	"github.com/yeying-community/router/internal/admin/model"
)

func TestChannelListItemExposesSingleUsageAmountField(t *testing.T) {
	item := buildChannelListItem(&model.PlatformChannel{Id: "channel-1", UsedQuota: 42})
	data, err := json.Marshal(item)
	if err != nil {
		t.Fatalf("marshal channel list item: %v", err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		t.Fatalf("unmarshal channel list item: %v", err)
	}
	if _, ok := fields["used_amount"]; !ok {
		t.Fatal("used_amount missing from channel list item")
	}
	if _, ok := fields["used_quota"]; ok {
		t.Fatal("used_quota must not be returned from channel list item")
	}
}

func TestSanitizeChannelForResponseSetsKeyPreviewAndClearsKey(t *testing.T) {
	row := &model.PlatformChannel{
		Id:  "channel-1",
		Key: "sk-test-secret-value",
	}

	sanitizeChannelForResponse(row)

	if !row.KeySet {
		t.Fatalf("KeySet=false, want true")
	}
	if row.Key != "" {
		t.Fatalf("Key=%q, want empty", row.Key)
	}
	if row.KeyPreview != "sk-**************lue" {
		t.Fatalf("KeyPreview=%q, want sk-**************lue", row.KeyPreview)
	}
}

func TestSanitizeChannelForResponseMasksShortKey(t *testing.T) {
	row := &model.PlatformChannel{
		Id:  "channel-1",
		Key: "abc123",
	}

	sanitizeChannelForResponse(row)

	if row.KeyPreview != "******" {
		t.Fatalf("KeyPreview=%q, want ******", row.KeyPreview)
	}
}
