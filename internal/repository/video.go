package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"vihi-video-service/internal/models"
)

// VideoRepository handles video database operations
type VideoRepository struct {
	db *sqlx.DB
}

// NewVideoRepository creates a new video repository
func NewVideoRepository(db *sqlx.DB) *VideoRepository {
	return &VideoRepository{db: db}
}

const videoSelectColumns = "id, user_id, caption, status, visibility, duration_ms, sound_id, sound_start_ms, location_lat, location_lng, place_name, place_id, view_count, like_count, comment_count, share_count, save_count, metadata, content_hash, published_at, created_at, updated_at, deleted_at, is_job"

// Create inserts a new video into the database
func (r *VideoRepository) Create(ctx context.Context, video *models.Video) error {
	query := `
		INSERT INTO videos (
			id, user_id, caption, status, visibility, duration_ms,
			sound_id, sound_start_ms, location_lat, location_lng, place_name, place_id,
			metadata, content_hash, is_job, created_at, updated_at
		) VALUES (
			$1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17
		)
	`

	now := time.Now()
	if video.ID == uuid.Nil {
		video.ID = uuid.New()
	}
	video.CreatedAt = now
	video.UpdatedAt = now

	_, err := r.db.ExecContext(ctx, query,
		video.ID, video.UserID, video.Caption, video.Status, video.Visibility, video.DurationMs,
		video.SoundID, video.SoundStartMs, video.LocationLat, video.LocationLng, video.PlaceName, video.PlaceID,
		video.Metadata, video.ContentHash, video.IsJob, video.CreatedAt, video.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("failed to create video: %w", err)
	}

	return nil
}

// GetByID retrieves a video by its ID (excludes soft-deleted videos)
func (r *VideoRepository) GetByID(ctx context.Context, id uuid.UUID) (*models.Video, error) {
	query := fmt.Sprintf(`SELECT %s FROM videos WHERE id = $1 AND deleted_at IS NULL`, videoSelectColumns)

	var video models.Video
	if err := r.db.GetContext(ctx, &video, query, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get video: %w", err)
	}

	return &video, nil
}

// Update updates a video in the database
func (r *VideoRepository) Update(ctx context.Context, video *models.Video) error {
	query := `
		UPDATE videos SET
			caption = $2,
			status = $3,
			visibility = $4,
			duration_ms = $5,
			sound_id = $6,
			sound_start_ms = $7,
			location_lat = $8,
			location_lng = $9,
			place_name = $10,
			place_id = $11,
			view_count = $12,
			like_count = $13,
			comment_count = $14,
			share_count = $15,
			save_count = $16,
			metadata = $17,
			content_hash = $18,
			published_at = $19,
			is_job = $20,
			updated_at = $21
		WHERE id = $1
	`

	video.UpdatedAt = time.Now()

	_, err := r.db.ExecContext(ctx, query,
		video.ID, video.Caption, video.Status, video.Visibility, video.DurationMs,
		video.SoundID, video.SoundStartMs, video.LocationLat, video.LocationLng, video.PlaceName, video.PlaceID,
		video.ViewCount, video.LikeCount, video.CommentCount, video.ShareCount, video.SaveCount,
		video.Metadata, video.ContentHash, video.PublishedAt, video.IsJob, video.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("failed to update video: %w", err)
	}

	return nil
}

// UpdateStatus updates only the status of a video
func (r *VideoRepository) UpdateStatus(ctx context.Context, id uuid.UUID, status string) error {
	query := `UPDATE videos SET status = $2, updated_at = $3 WHERE id = $1`
	_, err := r.db.ExecContext(ctx, query, id, status, time.Now())
	return err
}

// UpdateStatusAndPublish updates status to ready and sets published_at
func (r *VideoRepository) UpdateStatusAndPublish(ctx context.Context, id uuid.UUID) error {
	now := time.Now()
	query := `UPDATE videos SET status = $2, published_at = $3, updated_at = $3 WHERE id = $1`
	_, err := r.db.ExecContext(ctx, query, id, models.VideoStatusReady, now)
	return err
}

// Delete soft-deletes a video by setting deleted_at timestamp
func (r *VideoRepository) Delete(ctx context.Context, id uuid.UUID) error {
	query := `UPDATE videos SET deleted_at = $2, updated_at = $2 WHERE id = $1 AND deleted_at IS NULL`
	_, err := r.db.ExecContext(ctx, query, id, time.Now())
	return err
}

// SoftDelete is an alias for Delete - soft-deletes a video by setting deleted_at timestamp
func (r *VideoRepository) SoftDelete(ctx context.Context, id uuid.UUID) error {
	return r.Delete(ctx, id)
}

// HardDelete permanently removes a video from the database
func (r *VideoRepository) HardDelete(ctx context.Context, id uuid.UUID) error {
	query := `DELETE FROM videos WHERE id = $1`
	_, err := r.db.ExecContext(ctx, query, id)
	return err
}

// ListByUserID retrieves videos for a specific user with pagination
func (r *VideoRepository) ListByUserID(ctx context.Context, userID uuid.UUID, visibility *string, limit, offset int) ([]*models.Video, int64, error) {
	var args []interface{}
	args = append(args, userID)

	whereClause := "user_id = $1 AND status != $2"
	args = append(args, models.VideoStatusDeleted)

	if visibility != nil {
		whereClause += " AND visibility = $3"
		args = append(args, *visibility)
	}

	// Get total count
	countQuery := fmt.Sprintf("SELECT COUNT(*) FROM videos WHERE %s", whereClause)
	var total int64
	if err := r.db.GetContext(ctx, &total, countQuery, args...); err != nil {
		return nil, 0, fmt.Errorf("failed to count videos: %w", err)
	}

	// Get videos
	query := fmt.Sprintf(`
		SELECT %s FROM videos 
		WHERE %s
		ORDER BY created_at DESC
		LIMIT $%d OFFSET $%d
	`, videoSelectColumns, whereClause, len(args)+1, len(args)+2)

	args = append(args, limit, offset)

	var videos []*models.Video
	if err := r.db.SelectContext(ctx, &videos, query, args...); err != nil {
		return nil, 0, fmt.Errorf("failed to list videos: %w", err)
	}

	return videos, total, nil
}

// ListPublic retrieves public, ready videos with pagination (excludes soft-deleted)
func (r *VideoRepository) ListPublic(ctx context.Context, limit, offset int) ([]*models.Video, int64, error) {
	// Get total count - uses idx_videos_feed partial index
	countQuery := `SELECT COUNT(*) FROM videos WHERE visibility = $1 AND status = $2 AND deleted_at IS NULL`
	var total int64
	if err := r.db.GetContext(ctx, &total, countQuery, models.VideoVisibilityPublic, models.VideoStatusReady); err != nil {
		return nil, 0, fmt.Errorf("failed to count videos: %w", err)
	}

	// Get videos - uses idx_videos_feed partial index
	query := fmt.Sprintf(`
		SELECT %s FROM videos 
		WHERE visibility = $1 AND status = $2 AND deleted_at IS NULL
		ORDER BY published_at DESC NULLS LAST
		LIMIT $3 OFFSET $4
	`, videoSelectColumns)

	var videos []*models.Video
	if err := r.db.SelectContext(ctx, &videos, query, models.VideoVisibilityPublic, models.VideoStatusReady, limit, offset); err != nil {
		return nil, 0, fmt.Errorf("failed to list videos: %w", err)
	}

	return videos, total, nil
}

// ListByStatus retrieves videos by status with pagination
func (r *VideoRepository) ListByStatus(ctx context.Context, status string, limit, offset int) ([]*models.Video, error) {
	query := fmt.Sprintf(`
		SELECT %s FROM videos 
		WHERE status = $1
		ORDER BY created_at DESC
		LIMIT $2 OFFSET $3
	`, videoSelectColumns)

	var videos []*models.Video
	if err := r.db.SelectContext(ctx, &videos, query, status, limit, offset); err != nil {
		return nil, fmt.Errorf("failed to list videos by status: %w", err)
	}

	return videos, nil
}

// ListBySoundID retrieves videos using a specific sound
func (r *VideoRepository) ListBySoundID(ctx context.Context, soundID uuid.UUID, limit, offset int) ([]*models.Video, int64, error) {
	// Get total count
	countQuery := `SELECT COUNT(*) FROM videos WHERE sound_id = $1 AND visibility = $2 AND status = $3`
	var total int64
	if err := r.db.GetContext(ctx, &total, countQuery, soundID, models.VideoVisibilityPublic, models.VideoStatusReady); err != nil {
		return nil, 0, fmt.Errorf("failed to count videos: %w", err)
	}

	// Get videos
	query := fmt.Sprintf(`
		SELECT %s FROM videos 
		WHERE sound_id = $1 AND visibility = $2 AND status = $3
		ORDER BY published_at DESC
		LIMIT $4 OFFSET $5
	`, videoSelectColumns)

	var videos []*models.Video
	if err := r.db.SelectContext(ctx, &videos, query, soundID, models.VideoVisibilityPublic, models.VideoStatusReady, limit, offset); err != nil {
		return nil, 0, fmt.Errorf("failed to list videos by sound: %w", err)
	}

	return videos, total, nil
}

// SearchByDescription performs full-text search on video descriptions
func (r *VideoRepository) SearchByDescription(ctx context.Context, query string, limit, offset int) ([]*models.Video, int64, error) {
	// Sanitize and prepare search query - remove special tsquery operators
	// Replace special characters that cause tsquery syntax errors
	replacer := strings.NewReplacer(
		"&", "",
		"|", "",
		"!", "",
		"(", "",
		")", "",
		":", "",
		"*", "",
		"'", "",
	)
	sanitized := replacer.Replace(query)

	// Join words with AND operator
	searchQuery := strings.Join(strings.Fields(sanitized), " & ")

	// Get total count
	countSQL := `
		SELECT COUNT(*) FROM videos 
		WHERE visibility = $1 AND status = $2 
		AND to_tsvector('english', COALESCE(caption, '')) @@ to_tsquery('english', $3)
	`
	var total int64
	if err := r.db.GetContext(ctx, &total, countSQL, models.VideoVisibilityPublic, models.VideoStatusReady, searchQuery); err != nil {
		return nil, 0, fmt.Errorf("failed to count search results: %w", err)
	}

	// Get videos
	sql := fmt.Sprintf(`
		SELECT %s FROM videos 
		WHERE visibility = $1 AND status = $2 
		AND to_tsvector('english', COALESCE(caption, '')) @@ to_tsquery('english', $3)
		ORDER BY published_at DESC
		LIMIT $4 OFFSET $5
	`, videoSelectColumns)

	var videos []*models.Video
	if err := r.db.SelectContext(ctx, &videos, sql, models.VideoVisibilityPublic, models.VideoStatusReady, searchQuery, limit, offset); err != nil {
		return nil, 0, fmt.Errorf("failed to search videos: %w", err)
	}

	return videos, total, nil
}

// ListByLocation retrieves videos near a geographic location
func (r *VideoRepository) ListByLocation(ctx context.Context, lat, lng, radiusKm float64, limit, offset int) ([]*models.Video, int64, error) {
	// Use Haversine formula for distance calculation
	// This is a simplified version - for production, consider using PostGIS
	const earthRadiusKm = 6371.0

	countQuery := `
		SELECT COUNT(*) FROM videos 
		WHERE visibility = $1 AND status = $2
		AND location_lat IS NOT NULL AND location_lng IS NOT NULL
		AND (
			$3 * acos(
				cos(radians($4)) * cos(radians(location_lat)) * 
				cos(radians(location_lng) - radians($5)) + 
				sin(radians($4)) * sin(radians(location_lat))
			)
		) <= $6
	`
	var total int64
	if err := r.db.GetContext(ctx, &total, countQuery,
		models.VideoVisibilityPublic, models.VideoStatusReady,
		earthRadiusKm, lat, lng, radiusKm); err != nil {
		return nil, 0, fmt.Errorf("failed to count videos by location: %w", err)
	}

	query := fmt.Sprintf(`
		SELECT %s FROM videos
		WHERE visibility = $1 AND status = $2
		AND location_lat IS NOT NULL AND location_lng IS NOT NULL
		AND (
			$3 * acos(
				cos(radians($4)) * cos(radians(location_lat)) *
				cos(radians(location_lng) - radians($5)) +
				sin(radians($4)) * sin(radians(location_lat))
			)
		) <= $6
		ORDER BY (
			$3 * acos(
				cos(radians($4)) * cos(radians(location_lat)) *
				cos(radians(location_lng) - radians($5)) +
				sin(radians($4)) * sin(radians(location_lat))
			)
		)
		LIMIT $7 OFFSET $8
	`, videoSelectColumns)

	var videos []*models.Video
	if err := r.db.SelectContext(ctx, &videos, query,
		models.VideoVisibilityPublic, models.VideoStatusReady,
		earthRadiusKm, lat, lng, radiusKm, limit, offset); err != nil {
		return nil, 0, fmt.Errorf("failed to list videos by location: %w", err)
	}

	return videos, total, nil
}

// IncrementViewCount increments the view count for a video in the normalized stats table
func (r *VideoRepository) IncrementViewCount(ctx context.Context, id uuid.UUID) (int64, error) {
	query := `
		UPDATE video_stats SET view_count = view_count + 1, updated_at = $2
		WHERE video_id = $1
		RETURNING view_count
	`

	var newCount int64
	if err := r.db.GetContext(ctx, &newCount, query, id, time.Now()); err != nil {
		return 0, fmt.Errorf("failed to increment view count in stats table: %w", err)
	}

	// Optionally sync back to videos table for read performance (eventual consistency)
	go func() {
		syncCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = r.db.ExecContext(syncCtx, "UPDATE videos SET view_count = $2 WHERE id = $1", id, newCount)
	}()

	return newCount, nil
}

// UpdateStats updates video stats in the normalized table
func (r *VideoRepository) UpdateStats(ctx context.Context, id uuid.UUID, viewCount, likeCount, commentCount, shareCount, saveCount int64) error {
	query := `
		INSERT INTO video_stats (video_id, view_count, like_count, comment_count, share_count, save_count, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (video_id) DO UPDATE SET
			view_count = $2,
			like_count = $3,
			comment_count = $4,
			share_count = $5,
			save_count = $6,
			updated_at = $7
	`

	_, err := r.db.ExecContext(ctx, query, id, viewCount, likeCount, commentCount, shareCount, saveCount, time.Now())

	// Sync back to main table
	if err == nil {
		go func() {
			syncCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_, _ = r.db.ExecContext(syncCtx, `
				UPDATE videos SET 
					view_count = $2, like_count = $3, comment_count = $4, 
					share_count = $5, save_count = $6 
				WHERE id = $1`,
				id, viewCount, likeCount, commentCount, shareCount, saveCount)
		}()
	}

	return err
}

// GetStats retrieves statistics for a video
func (r *VideoRepository) GetStats(ctx context.Context, videoID uuid.UUID) (*models.VideoStats, error) {
	query := `SELECT video_id, view_count, like_count, comment_count, share_count, save_count, updated_at FROM video_stats WHERE video_id = $1`
	var stats models.VideoStats
	if err := r.db.GetContext(ctx, &stats, query, videoID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &stats, nil
}

// GetStatsByVideoIDs retrieves statistics for multiple videos in batch
func (r *VideoRepository) GetStatsByVideoIDs(ctx context.Context, videoIDs []uuid.UUID) (map[uuid.UUID]*models.VideoStats, error) {
	if len(videoIDs) == 0 {
		return make(map[uuid.UUID]*models.VideoStats), nil
	}

	query, args, err := sqlx.In(`SELECT video_id, view_count, like_count, comment_count, share_count, save_count, updated_at FROM video_stats WHERE video_id IN (?)`, videoIDs)
	if err != nil {
		return nil, fmt.Errorf("failed to build IN query for stats: %w", err)
	}
	query = r.db.Rebind(query)

	var statsList []*models.VideoStats
	if err := r.db.SelectContext(ctx, &statsList, query, args...); err != nil {
		return nil, fmt.Errorf("failed to batch get stats: %w", err)
	}

	result := make(map[uuid.UUID]*models.VideoStats)
	for _, s := range statsList {
		result[s.VideoID] = s
	}
	return result, nil
}

// RefreshSearchIndex refreshes the video_search_index materialized view concurrently
// This is a non-blocking operation that allows reads during refresh
func (r *VideoRepository) RefreshSearchIndex(ctx context.Context) error {
	_, err := r.db.ExecContext(ctx, "REFRESH MATERIALIZED VIEW CONCURRENTLY video_search_index")
	if err != nil {
		return fmt.Errorf("failed to refresh search index: %w", err)
	}
	return nil
}
