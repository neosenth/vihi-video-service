package models

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
)

// VideoStatus represents the current state of a video
const (
	VideoStatusPending    = "pending"
	VideoStatusUploading  = "uploading"
	VideoStatusProcessing = "processing"
	VideoStatusReady      = "ready"
	VideoStatusFailed     = "failed"
	VideoStatusDeleted    = "deleted"
)

// VideoVisibility represents who can see a video
const (
	VideoVisibilityPublic  = "public"
	VideoVisibilityPrivate = "private"
)

// Video represents a video in the system
type Video struct {
	ID           uuid.UUID  `db:"id"`
	UserID       uuid.UUID  `db:"user_id"`
	Description  *string    `db:"description"`
	Status       string     `db:"status"`
	Visibility   string     `db:"visibility"`
	DurationMs   *int32     `db:"duration_ms"`
	SoundID      *uuid.UUID `db:"sound_id"`
	SoundStartMs *int32     `db:"sound_start_ms"`

	// Location data
	LocationLat *float64 `db:"location_lat"`
	LocationLng *float64 `db:"location_lng"`
	PlaceName   *string  `db:"place_name"`
	PlaceID     *string  `db:"place_id"`

	// Stats (eventually consistent, moved to VideoStats table)
	ViewCount    int64 `db:"view_count"`
	LikeCount    int64 `db:"like_count"`
	CommentCount int64 `db:"comment_count"`
	ShareCount   int64 `db:"share_count"`
	SaveCount    int64 `db:"save_count"`

	// Flexible metadata (JSONB)
	Metadata    JSONB   `db:"metadata"`
	ContentHash *string `db:"content_hash"`

	// Timestamps
	PublishedAt *time.Time `db:"published_at"`
	CreatedAt   time.Time  `db:"created_at"`
	UpdatedAt   time.Time  `db:"updated_at"`
	DeletedAt   *time.Time `db:"deleted_at"` // Soft delete timestamp

	// Joined fields (not stored in videos table)
	Sound    *Sound       `db:"-"`
	Hashtags []string     `db:"-"`
	Mentions []string     `db:"-"`
	Files    []*VideoFile `db:"-"`
	Creator  *UserSummary `db:"-"`
}

// IsPublic returns true if the video is publicly visible
func (v *Video) IsPublic() bool {
	return v.Visibility == VideoVisibilityPublic
}

// IsReady returns true if the video is ready for playback
func (v *Video) IsReady() bool {
	return v.Status == VideoStatusReady
}

// IsDeleted returns true if the video has been soft deleted
func (v *Video) IsDeleted() bool {
	return v.DeletedAt != nil
}

// CanBeViewedBy checks if a user can view this video
func (v *Video) CanBeViewedBy(userID *uuid.UUID) bool {
	// Public videos can be viewed by anyone
	if v.IsPublic() {
		return true
	}
	// Private videos can only be viewed by the owner
	if userID != nil && *userID == v.UserID {
		return true
	}
	return false
}

// CanBeEditedBy checks if a user can edit this video
func (v *Video) CanBeEditedBy(userID uuid.UUID) bool {
	return v.UserID == userID
}

// GetThumbnailURL returns the thumbnail URL from the video files
func (v *Video) GetThumbnailURL() string {
	for _, f := range v.Files {
		if f.FileType == FileTypeThumbnail {
			return f.GetPublicURL()
		}
	}
	return ""
}

// GetVideoURL returns the primary video URL
func (v *Video) GetVideoURL() string {
	// Prefer HLS, then highest quality progressive
	for _, f := range v.Files {
		if f.FileType == FileTypeHLS {
			return f.GetPublicURL()
		}
	}
	// Fall back to source or highest quality
	for _, f := range v.Files {
		if f.FileType == FileTypeSource || f.FileType == FileTypeProgressive {
			return f.GetPublicURL()
		}
	}
	return ""
}

// Location represents a geographic location
type Location struct {
	Latitude  float64
	Longitude float64
	PlaceName string
	PlaceID   string
}

// UserSummary contains minimal user info for embedding in videos
type UserSummary struct {
	ID        uuid.UUID
	Username  string
	AvatarURL string
}

// VideoStats represents statistics for a video
type VideoStats struct {
	VideoID      uuid.UUID `db:"video_id"`
	ViewCount    int64     `db:"view_count"`
	LikeCount    int64     `db:"like_count"`
	CommentCount int64     `db:"comment_count"`
	ShareCount   int64     `db:"share_count"`
	SaveCount    int64     `db:"save_count"`
	UpdatedAt    time.Time `db:"updated_at"`
}

// JSONB is a map[string]interface{} representing a JSON object in PostgreSQL
type JSONB map[string]interface{}

// Value implements the driver.Valuer interface
func (j JSONB) Value() (driver.Value, error) {
	return json.Marshal(j)
}

// Scan implements the sql.Scanner interface
func (j *JSONB) Scan(value interface{}) error {
	b, ok := value.([]byte)
	if !ok {
		return errors.New("type assertion to []byte failed")
	}

	return json.Unmarshal(b, &j)
}
