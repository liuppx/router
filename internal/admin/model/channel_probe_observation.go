package model

import (
	"fmt"
	"strings"
	"time"

	"github.com/yeying-community/router/common/random"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	ChannelProbeObservationPending = "pending"
	ChannelProbeObservationSuccess = "success"
	ChannelProbeObservationFailure = "failure"
	ChannelProbeObservationSkipped = "skipped"
	ChannelProbeObservationMissed  = "missed"
	ChannelProbeSourceTraffic      = "traffic"
	ChannelProbeSourceAutomatic    = "automatic_probe"
	channelProbeStaleAfterSeconds  = int64(15 * 60)
)

// ChannelProbeObservation records one channel's health sample for a closed
// five-minute bucket. The unique bucket index makes scheduling idempotent
// across worker instances and restarts.
type ChannelProbeObservation struct {
	ID          string `json:"id" gorm:"type:char(36);primaryKey"`
	ChannelID   string `json:"channel_id" gorm:"type:varchar(64);not null;uniqueIndex:idx_channel_probe_bucket,priority:1;index"`
	OwnerID     string `json:"owner_id,omitempty" gorm:"type:char(36);index"`
	BucketStart int64  `json:"bucket_start" gorm:"not null;uniqueIndex:idx_channel_probe_bucket,priority:2;index"`
	Source      string `json:"source" gorm:"type:varchar(32);not null;default:'automatic_probe';index"`
	State       string `json:"state" gorm:"type:varchar(16);not null;default:'pending';index"`
	Model       string `json:"model,omitempty" gorm:"type:varchar(255)"`
	Endpoint    string `json:"endpoint,omitempty" gorm:"type:varchar(255)"`
	Message     string `json:"message,omitempty" gorm:"type:text"`
	StartedAt   int64  `json:"started_at"`
	CompletedAt int64  `json:"completed_at"`
}

const (
	ChannelModelAvailabilityTableName = "channel_model_availability"
	ChannelModelAvailabilityPresent   = "present"
	ChannelModelAvailabilityMissing   = "missing"
)

type ChannelModelAvailability struct {
	ChannelID     string `json:"channel_id" gorm:"primaryKey;type:varchar(64)"`
	Model         string `json:"model" gorm:"primaryKey;type:varchar(255)"`
	UpstreamModel string `json:"upstream_model" gorm:"type:varchar(255);not null;default:''"`
	State         string `json:"state" gorm:"type:varchar(16);not null;index"`
	CheckedAt     int64  `json:"checked_at" gorm:"bigint;not null;index"`
	MissingSince  int64  `json:"missing_since" gorm:"bigint;not null;default:0"`
}

func (ChannelModelAvailability) TableName() string { return ChannelModelAvailabilityTableName }

// ReconcileChannelModelAvailability returns model mappings that disappeared
// from the latest successful upstream catalogue response. Empty responses
// are not accepted as authoritative by callers.
func ReconcileChannelModelAvailability(db *gorm.DB, channelID string, configured []ChannelModel, upstream []ChannelModel, checkedAt int64) ([]ChannelModelAvailability, error) {
	if db == nil {
		return nil, fmt.Errorf("database handle is nil")
	}
	if checkedAt <= 0 {
		checkedAt = time.Now().Unix()
	}
	returned := make(map[string]struct{}, len(upstream))
	for _, row := range upstream {
		name := strings.TrimSpace(row.Model)
		if name == "" {
			name = strings.TrimSpace(row.UpstreamModel)
		}
		if name != "" {
			returned[name] = struct{}{}
		}
	}
	missing := make([]ChannelModelAvailability, 0)
	err := db.Transaction(func(tx *gorm.DB) error {
		for _, row := range configured {
			logical := strings.TrimSpace(row.Model)
			upstreamName := strings.TrimSpace(row.UpstreamModel)
			if logical == "" {
				logical = upstreamName
			}
			if upstreamName == "" {
				upstreamName = logical
			}
			if logical == "" {
				continue
			}
			_, exists := returned[upstreamName]
			state := ChannelModelAvailabilityPresent
			missingSince := int64(0)
			if !exists {
				state = ChannelModelAvailabilityMissing
				missingSince = checkedAt
			}
			current := ChannelModelAvailability{}
			err := tx.Where("channel_id = ? AND model = ?", strings.TrimSpace(channelID), logical).First(&current).Error
			if err != nil && err != gorm.ErrRecordNotFound {
				return err
			}
			if state == ChannelModelAvailabilityMissing && current.State != ChannelModelAvailabilityMissing {
				missing = append(missing, ChannelModelAvailability{ChannelID: strings.TrimSpace(channelID), Model: logical, UpstreamModel: upstreamName, State: state, CheckedAt: checkedAt, MissingSince: checkedAt})
			}
			if state == ChannelModelAvailabilityMissing && current.MissingSince > 0 {
				missingSince = current.MissingSince
			}
			row := ChannelModelAvailability{ChannelID: strings.TrimSpace(channelID), Model: logical, UpstreamModel: upstreamName, State: state, CheckedAt: checkedAt, MissingSince: missingSince}
			if err := tx.Save(&row).Error; err != nil {
				return err
			}
		}
		return nil
	})
	return missing, err
}

func (ChannelProbeObservation) TableName() string { return "channel_probe_observations" }

func ClaimChannelProbeBucket(db *gorm.DB, channelID string, ownerID string, bucketStart int64, modelName string, endpoint string, now int64) (bool, error) {
	if db == nil {
		return false, fmt.Errorf("database handle is nil")
	}
	channelID = strings.TrimSpace(channelID)
	if channelID == "" || bucketStart <= 0 {
		return false, nil
	}
	if now <= 0 {
		now = time.Now().Unix()
	}
	row := ChannelProbeObservation{
		ID: random.GetUUID(), ChannelID: channelID, OwnerID: strings.TrimSpace(ownerID),
		BucketStart: bucketStart, Source: ChannelProbeSourceAutomatic,
		State: ChannelProbeObservationPending, Model: strings.TrimSpace(modelName),
		Endpoint: strings.TrimSpace(endpoint), StartedAt: now,
	}
	result := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&row)
	if result.Error != nil {
		return false, result.Error
	}
	return result.RowsAffected > 0, nil
}

func MarkStaleChannelProbeBucketsMissed(db *gorm.DB, now int64) (int64, error) {
	if db == nil {
		return 0, fmt.Errorf("database handle is nil")
	}
	if now <= 0 {
		now = time.Now().Unix()
	}
	result := db.Model(&ChannelProbeObservation{}).
		Where("state = ? AND started_at <= ?", ChannelProbeObservationPending, now-channelProbeStaleAfterSeconds).
		Updates(map[string]any{
			"state":        ChannelProbeObservationMissed,
			"message":      "探测任务超时或进程中断",
			"completed_at": now,
		})
	return result.RowsAffected, result.Error
}

func CompleteChannelProbeBucket(db *gorm.DB, channelID string, bucketStart int64, state string, message string, completedAt int64) error {
	if db == nil {
		return fmt.Errorf("database handle is nil")
	}
	if completedAt <= 0 {
		completedAt = time.Now().Unix()
	}
	switch strings.TrimSpace(state) {
	case ChannelProbeObservationSuccess, ChannelProbeObservationFailure, ChannelProbeObservationSkipped, ChannelProbeObservationMissed:
	default:
		return fmt.Errorf("invalid channel probe state %q", state)
	}
	return db.Model(&ChannelProbeObservation{}).
		Where("channel_id = ? AND bucket_start = ? AND state = ?", strings.TrimSpace(channelID), bucketStart, ChannelProbeObservationPending).
		Updates(map[string]any{"state": state, "message": strings.TrimSpace(message), "completed_at": completedAt}).Error
}
