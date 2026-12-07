package model

import (
	"testing"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestClaimChannelProbeBucketIsIdempotentAcrossRepeatedScans(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=private"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&ChannelProbeObservation{}); err != nil {
		t.Fatalf("migrate observations: %v", err)
	}

	claimed, err := ClaimChannelProbeBucket(db, "personal:channel-1", "owner-1", 1800000000, "model-a", "/v1/chat/completions", 1800000300)
	if err != nil || !claimed {
		t.Fatalf("first claim = %v, %v, want true", claimed, err)
	}
	claimed, err = ClaimChannelProbeBucket(db, "personal:channel-1", "owner-1", 1800000000, "model-a", "/v1/chat/completions", 1800000301)
	if err != nil || claimed {
		t.Fatalf("duplicate claim = %v, %v, want false", claimed, err)
	}

	var count int64
	if err := db.Model(&ChannelProbeObservation{}).Count(&count).Error; err != nil {
		t.Fatalf("count observations: %v", err)
	}
	if count != 1 {
		t.Fatalf("observation count = %d, want 1", count)
	}
}

func TestMarkStaleChannelProbeBucketsMissed(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=private"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&ChannelProbeObservation{}); err != nil {
		t.Fatalf("migrate observations: %v", err)
	}
	bucketStart := int64(1800000000)
	firstStart := bucketStart + 30
	claimed, err := ClaimChannelProbeBucket(db, "channel-1", "owner-1", bucketStart, "model-a", "/v1/chat/completions", firstStart)
	if err != nil || !claimed {
		t.Fatalf("initial claim = %v, %v, want true", claimed, err)
	}
	claimed, err = ClaimChannelProbeBucket(db, "channel-2", "owner-2", bucketStart, "model-b", "/v1/responses", firstStart+60)
	if err != nil || !claimed {
		t.Fatalf("recent claim = %v, %v, want true", claimed, err)
	}
	updated, err := MarkStaleChannelProbeBucketsMissed(db, firstStart+channelProbeStaleAfterSeconds)
	if err != nil || updated != 1 {
		t.Fatalf("MarkStaleChannelProbeBucketsMissed() = %d, %v, want 1", updated, err)
	}

	var observation ChannelProbeObservation
	if err := db.Where("channel_id = ? AND bucket_start = ?", "channel-1", bucketStart).First(&observation).Error; err != nil {
		t.Fatalf("read observation: %v", err)
	}
	if observation.State != ChannelProbeObservationMissed || observation.CompletedAt != firstStart+channelProbeStaleAfterSeconds {
		t.Fatalf("stale observation = %+v, want missed with completion time", observation)
	}
	observation = ChannelProbeObservation{}
	if err := db.Where("channel_id = ? AND bucket_start = ?", "channel-2", bucketStart).First(&observation).Error; err != nil {
		t.Fatalf("read recent observation: %v", err)
	}
	if observation.State != ChannelProbeObservationPending {
		t.Fatalf("recent observation state = %q, want pending", observation.State)
	}
}

func TestReconcileChannelModelAvailabilityAlertsOnlyOnMissingTransition(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=private"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&ChannelModelAvailability{}); err != nil {
		t.Fatalf("migrate availability: %v", err)
	}
	configured := []ChannelModel{{Model: "logical-model", UpstreamModel: "upstream-model"}}
	missing, err := ReconcileChannelModelAvailability(db, "channel-1", configured, []ChannelModel{{Model: "other-model"}}, 100)
	if err != nil || len(missing) != 1 || missing[0].Model != "logical-model" {
		t.Fatalf("initial missing = %#v, %v", missing, err)
	}
	missing, err = ReconcileChannelModelAvailability(db, "channel-1", configured, []ChannelModel{{Model: "other-model"}}, 200)
	if err != nil || len(missing) != 0 {
		t.Fatalf("repeated missing = %#v, %v, want no repeated alert", missing, err)
	}
	missing, err = ReconcileChannelModelAvailability(db, "channel-1", configured, []ChannelModel{{Model: "upstream-model"}}, 300)
	if err != nil || len(missing) != 0 {
		t.Fatalf("restored model = %#v, %v", missing, err)
	}
	missing, err = ReconcileChannelModelAvailability(db, "channel-1", configured, []ChannelModel{{Model: "other-model"}}, 400)
	if err != nil || len(missing) != 1 || missing[0].MissingSince != 400 {
		t.Fatalf("second missing transition = %#v, %v", missing, err)
	}
}
