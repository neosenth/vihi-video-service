package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"vihi-video-service/internal/models"
)

// HashtagRepository handles hashtag database operations
type HashtagRepository struct {
	db *sqlx.DB
}

// NewHashtagRepository creates a new hashtag repository
func NewHashtagRepository(db *sqlx.DB) *HashtagRepository {
	return &HashtagRepository{db: db}
}

const hashtagSelectColumns = "id, name, use_count, created_at, updated_at"

// Create inserts a new hashtag into the database
func (r *HashtagRepository) Create(ctx context.Context, hashtag *models.Hashtag) error {
	query := `
		INSERT INTO hashtags (id, name, use_count, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5)
	`

	now := time.Now()
	if hashtag.ID == uuid.Nil {
		hashtag.ID = uuid.New()
	}
	hashtag.CreatedAt = now
	hashtag.UpdatedAt = now

	_, err := r.db.ExecContext(ctx, query,
		hashtag.ID, hashtag.Name, hashtag.UseCount, hashtag.CreatedAt, hashtag.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("failed to create hashtag: %w", err)
	}

	return nil
}

// GetByID retrieves a hashtag by its ID
func (r *HashtagRepository) GetByID(ctx context.Context, id uuid.UUID) (*models.Hashtag, error) {
	query := fmt.Sprintf(`SELECT %s FROM hashtags WHERE id = $1`, hashtagSelectColumns)

	var hashtag models.Hashtag
	if err := r.db.GetContext(ctx, &hashtag, query, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get hashtag: %w", err)
	}

	return &hashtag, nil
}

// GetByName retrieves a hashtag by its name
func (r *HashtagRepository) GetByName(ctx context.Context, name string) (*models.Hashtag, error) {
	name = models.NormalizeHashtag(name)
	query := fmt.Sprintf(`SELECT %s FROM hashtags WHERE name = $1`, hashtagSelectColumns)

	var hashtag models.Hashtag
	if err := r.db.GetContext(ctx, &hashtag, query, name); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get hashtag: %w", err)
	}

	return &hashtag, nil
}

// GetOrCreate gets a hashtag by name, creating it if it doesn't exist
func (r *HashtagRepository) GetOrCreate(ctx context.Context, name string) (*models.Hashtag, error) {
	name = models.NormalizeHashtag(name)
	if !models.IsValidHashtag(name) {
		return nil, fmt.Errorf("invalid hashtag: %s", name)
	}

	// Try to get existing
	hashtag, err := r.GetByName(ctx, name)
	if err != nil {
		return nil, err
	}
	if hashtag != nil {
		return hashtag, nil
	}

	// Create new
	hashtag = &models.Hashtag{
		ID:       uuid.New(),
		Name:     name,
		UseCount: 0,
	}

	// Use upsert to handle race conditions
	query := `
		INSERT INTO hashtags (id, name, use_count, created_at, updated_at)
		VALUES ($1, $2, 0, $3, $3)
		ON CONFLICT (name) DO UPDATE SET updated_at = $3
		RETURNING id, name, use_count, created_at, updated_at
	`

	now := time.Now()
	if err := r.db.GetContext(ctx, hashtag, query, hashtag.ID, name, now); err != nil {
		return nil, fmt.Errorf("failed to create or get hashtag: %w", err)
	}

	return hashtag, nil
}

// Delete deletes a hashtag from the database
func (r *HashtagRepository) Delete(ctx context.Context, id uuid.UUID) error {
	query := `DELETE FROM hashtags WHERE id = $1`
	_, err := r.db.ExecContext(ctx, query, id)
	return err
}

// GetTrending retrieves the most used hashtags
func (r *HashtagRepository) GetTrending(ctx context.Context, limit int) ([]*models.Hashtag, error) {
	if limit <= 0 {
		limit = 20
	}

	query := fmt.Sprintf(`
		SELECT %s FROM hashtags 
		WHERE use_count > 0
		ORDER BY use_count DESC
		LIMIT $1
	`, hashtagSelectColumns)

	var hashtags []*models.Hashtag
	if err := r.db.SelectContext(ctx, &hashtags, query, limit); err != nil {
		return nil, fmt.Errorf("failed to get trending hashtags: %w", err)
	}

	return hashtags, nil
}

// Search searches hashtags by prefix
func (r *HashtagRepository) Search(ctx context.Context, prefix string, limit int) ([]*models.Hashtag, error) {
	if limit <= 0 {
		limit = 20
	}

	prefix = models.NormalizeHashtag(prefix)

	query := fmt.Sprintf(`
		SELECT %s FROM hashtags 
		WHERE name LIKE $1
		ORDER BY use_count DESC
		LIMIT $2
	`, hashtagSelectColumns)

	var hashtags []*models.Hashtag
	if err := r.db.SelectContext(ctx, &hashtags, query, prefix+"%", limit); err != nil {
		return nil, fmt.Errorf("failed to search hashtags: %w", err)
	}

	return hashtags, nil
}

// VideoHashtagRepository handles video-hashtag associations
type VideoHashtagRepository struct {
	db *sqlx.DB
}

// NewVideoHashtagRepository creates a new video hashtag repository
func NewVideoHashtagRepository(db *sqlx.DB) *VideoHashtagRepository {
	return &VideoHashtagRepository{db: db}
}

// Create associates a hashtag with a video
func (r *VideoHashtagRepository) Create(ctx context.Context, videoID, hashtagID uuid.UUID) error {
	query := `
		INSERT INTO video_hashtags (video_id, hashtag_id, created_at)
		VALUES ($1, $2, $3)
		ON CONFLICT (video_id, hashtag_id) DO NOTHING
	`

	_, err := r.db.ExecContext(ctx, query, videoID, hashtagID, time.Now())
	if err != nil {
		return fmt.Errorf("failed to associate hashtag with video: %w", err)
	}

	return nil
}

// Delete removes a hashtag association from a video
func (r *VideoHashtagRepository) Delete(ctx context.Context, videoID, hashtagID uuid.UUID) error {
	query := `DELETE FROM video_hashtags WHERE video_id = $1 AND hashtag_id = $2`
	_, err := r.db.ExecContext(ctx, query, videoID, hashtagID)
	return err
}

// DeleteByVideoID removes all hashtag associations for a video
func (r *VideoHashtagRepository) DeleteByVideoID(ctx context.Context, videoID uuid.UUID) error {
	query := `DELETE FROM video_hashtags WHERE video_id = $1`
	_, err := r.db.ExecContext(ctx, query, videoID)
	return err
}

// GetHashtagsByVideoID retrieves all hashtags for a video
func (r *VideoHashtagRepository) GetHashtagsByVideoID(ctx context.Context, videoID uuid.UUID) ([]*models.Hashtag, error) {
	// Use explicit columns to exclude description/category/etc not in model
	columns := "h.id, h.name, h.use_count, h.created_at, h.updated_at"
	query := fmt.Sprintf(`
		SELECT %s FROM hashtags h
		JOIN video_hashtags vh ON h.id = vh.hashtag_id
		WHERE vh.video_id = $1
		ORDER BY h.name
	`, columns)

	var hashtags []*models.Hashtag
	if err := r.db.SelectContext(ctx, &hashtags, query, videoID); err != nil {
		return nil, fmt.Errorf("failed to get hashtags for video: %w", err)
	}

	return hashtags, nil
}

// GetHashtagsByVideoIDs retrieves hashtags for multiple videos in a single query
func (r *VideoHashtagRepository) GetHashtagsByVideoIDs(ctx context.Context, videoIDs []uuid.UUID) (map[uuid.UUID][]*models.Hashtag, error) {
	if len(videoIDs) == 0 {
		return make(map[uuid.UUID][]*models.Hashtag), nil
	}

	query, args, err := sqlx.In(`
		SELECT vh.video_id, h.id, h.name, h.use_count, h.created_at, h.updated_at
		FROM hashtags h
		JOIN video_hashtags vh ON h.id = vh.hashtag_id
		WHERE vh.video_id IN (?)
		ORDER BY vh.video_id, h.name
	`, videoIDs)
	if err != nil {
		return nil, fmt.Errorf("failed to build IN query for video hashtags: %w", err)
	}
	query = r.db.Rebind(query)

	type hashtagRow struct {
		VideoID   uuid.UUID `db:"video_id"`
		ID        uuid.UUID `db:"id"`
		Name      string    `db:"name"`
		UseCount  int64     `db:"use_count"`
		CreatedAt time.Time `db:"created_at"`
		UpdatedAt time.Time `db:"updated_at"`
	}

	var rows []hashtagRow
	if err := r.db.SelectContext(ctx, &rows, query, args...); err != nil {
		return nil, fmt.Errorf("failed to get hashtags for videos: %w", err)
	}

	// Group hashtags by video ID
	result := make(map[uuid.UUID][]*models.Hashtag)
	for _, row := range rows {
		hashtag := &models.Hashtag{
			ID:        row.ID,
			Name:      row.Name,
			UseCount:  row.UseCount,
			CreatedAt: row.CreatedAt,
			UpdatedAt: row.UpdatedAt,
		}
		result[row.VideoID] = append(result[row.VideoID], hashtag)
	}

	return result, nil
}

// GetVideoIDsByHashtag retrieves video IDs that have a specific hashtag
func (r *VideoHashtagRepository) GetVideoIDsByHashtag(ctx context.Context, hashtagID uuid.UUID, limit, offset int) ([]uuid.UUID, int64, error) {
	// Get total count
	countQuery := `SELECT COUNT(*) FROM video_hashtags WHERE hashtag_id = $1`
	var total int64
	if err := r.db.GetContext(ctx, &total, countQuery, hashtagID); err != nil {
		return nil, 0, fmt.Errorf("failed to count videos: %w", err)
	}

	// Get video IDs
	query := `
		SELECT video_id FROM video_hashtags 
		WHERE hashtag_id = $1
		ORDER BY created_at DESC
		LIMIT $2 OFFSET $3
	`

	var videoIDs []uuid.UUID
	if err := r.db.SelectContext(ctx, &videoIDs, query, hashtagID, limit, offset); err != nil {
		return nil, 0, fmt.Errorf("failed to get video IDs: %w", err)
	}

	return videoIDs, total, nil
}

// SetVideoHashtags updates hashtags for a video (replaces existing)
func (r *VideoHashtagRepository) SetVideoHashtags(ctx context.Context, videoID uuid.UUID, hashtagIDs []uuid.UUID) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("failed to start transaction: %w", err)
	}
	defer tx.Rollback()

	// Delete existing associations
	if _, err := tx.ExecContext(ctx, `DELETE FROM video_hashtags WHERE video_id = $1`, videoID); err != nil {
		return fmt.Errorf("failed to delete existing hashtags: %w", err)
	}

	// Insert new associations
	if len(hashtagIDs) > 0 {
		query := `INSERT INTO video_hashtags (video_id, hashtag_id, created_at) VALUES ($1, $2, $3)`
		now := time.Now()
		for _, hashtagID := range hashtagIDs {
			if _, err := tx.ExecContext(ctx, query, videoID, hashtagID, now); err != nil {
				return fmt.Errorf("failed to add hashtag: %w", err)
			}
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("failed to commit transaction: %w", err)
	}

	return nil
}

// VideoMentionRepository handles video-mention associations
type VideoMentionRepository struct {
	db *sqlx.DB
}

// NewVideoMentionRepository creates a new video mention repository
func NewVideoMentionRepository(db *sqlx.DB) *VideoMentionRepository {
	return &VideoMentionRepository{db: db}
}

// Create associates a mention with a video
func (r *VideoMentionRepository) Create(ctx context.Context, videoID, mentionedUserID uuid.UUID) error {
	query := `
		INSERT INTO video_mentions (video_id, mentioned_user_id, created_at)
		VALUES ($1, $2, $3)
		ON CONFLICT (video_id, mentioned_user_id) DO NOTHING
	`

	_, err := r.db.ExecContext(ctx, query, videoID, mentionedUserID, time.Now())
	if err != nil {
		return fmt.Errorf("failed to create mention: %w", err)
	}

	return nil
}

// DeleteByVideoID removes all mentions for a video
func (r *VideoMentionRepository) DeleteByVideoID(ctx context.Context, videoID uuid.UUID) error {
	query := `DELETE FROM video_mentions WHERE video_id = $1`
	_, err := r.db.ExecContext(ctx, query, videoID)
	return err
}

// GetMentionedUserIDs retrieves all mentioned user IDs for a video
func (r *VideoMentionRepository) GetMentionedUserIDs(ctx context.Context, videoID uuid.UUID) ([]uuid.UUID, error) {
	query := `SELECT mentioned_user_id FROM video_mentions WHERE video_id = $1`

	var userIDs []uuid.UUID
	if err := r.db.SelectContext(ctx, &userIDs, query, videoID); err != nil {
		return nil, fmt.Errorf("failed to get mentions: %w", err)
	}

	return userIDs, nil
}

// GetMentionedUserIDsByVideoIDs retrieves mentions for multiple videos in a single query
func (r *VideoMentionRepository) GetMentionedUserIDsByVideoIDs(ctx context.Context, videoIDs []uuid.UUID) (map[uuid.UUID][]uuid.UUID, error) {
	if len(videoIDs) == 0 {
		return make(map[uuid.UUID][]uuid.UUID), nil
	}

	query, args, err := sqlx.In(`
		SELECT video_id, mentioned_user_id
		FROM video_mentions
		WHERE video_id IN (?)
		ORDER BY video_id
	`, videoIDs)
	if err != nil {
		return nil, fmt.Errorf("failed to build IN query for video mentions: %w", err)
	}
	query = r.db.Rebind(query)

	type mentionRow struct {
		VideoID         uuid.UUID `db:"video_id"`
		MentionedUserID uuid.UUID `db:"mentioned_user_id"`
	}

	var rows []mentionRow
	if err := r.db.SelectContext(ctx, &rows, query, args...); err != nil {
		return nil, fmt.Errorf("failed to get mentions for videos: %w", err)
	}

	// Group mentions by video ID
	result := make(map[uuid.UUID][]uuid.UUID)
	for _, row := range rows {
		result[row.VideoID] = append(result[row.VideoID], row.MentionedUserID)
	}

	return result, nil
}

// SetVideoMentions updates mentions for a video (replaces existing)
func (r *VideoMentionRepository) SetVideoMentions(ctx context.Context, videoID uuid.UUID, mentionedUserIDs []uuid.UUID) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("failed to start transaction: %w", err)
	}
	defer tx.Rollback()

	// Delete existing mentions
	if _, err := tx.ExecContext(ctx, `DELETE FROM video_mentions WHERE video_id = $1`, videoID); err != nil {
		return fmt.Errorf("failed to delete existing mentions: %w", err)
	}

	// Insert new mentions
	if len(mentionedUserIDs) > 0 {
		query := `INSERT INTO video_mentions (video_id, mentioned_user_id, created_at) VALUES ($1, $2, $3)`
		now := time.Now()
		for _, userID := range mentionedUserIDs {
			if _, err := tx.ExecContext(ctx, query, videoID, userID, now); err != nil {
				return fmt.Errorf("failed to add mention: %w", err)
			}
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("failed to commit transaction: %w", err)
	}

	return nil
}
