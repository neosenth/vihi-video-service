package repository

import (
	"context"
	"fmt"
	"strings"

	"vihi-video-service/internal/models"
)

// SearchByDescriptionImproved performs enhanced full-text search using the materialized view
// This method searches across both video descriptions AND hashtags for better results
func (r *VideoRepository) SearchByDescriptionImproved(ctx context.Context, query string, limit, offset int) ([]*models.Video, int64, error) {
	// Sanitize and prepare search query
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
	searchQuery := strings.Join(strings.Fields(sanitized), " & ")

	// Use materialized view for faster search across description + hashtags
	countSQL := `
		SELECT COUNT(*) FROM video_search_index
		WHERE status = $1 AND visibility = $2
		AND to_tsvector('english', searchable_text) @@ to_tsquery('english', $3)
	`
	var total int64
	if err := r.db.GetContext(ctx, &total, countSQL, models.VideoStatusReady, models.VideoVisibilityPublic, searchQuery); err != nil {
		return nil, 0, fmt.Errorf("failed to count search results: %w", err)
	}

	// Search with relevance ranking using the materialized view
	// Then join back to videos table to get full video data
	sql := `
		SELECT v.* FROM videos v
		INNER JOIN video_search_index vsi ON v.id = vsi.id
		WHERE vsi.status = $1 AND vsi.visibility = $2
		AND to_tsvector('english', vsi.searchable_text) @@ to_tsquery('english', $3)
		ORDER BY 
			-- Use the ranking function for better relevance
			calculate_video_search_rank(
				to_tsquery('english', $3),
				vsi.searchable_text,
				vsi.view_count,
				vsi.like_count,
				vsi.published_at
			) DESC,
			vsi.published_at DESC
		LIMIT $4 OFFSET $5
	`

	var videos []*models.Video
	if err := r.db.SelectContext(ctx, &videos, sql, models.VideoStatusReady, models.VideoVisibilityPublic, searchQuery, limit, offset); err != nil {
		return nil, 0, fmt.Errorf("failed to search videos: %w", err)
	}

	return videos, total, nil
}

// SearchByDescriptionWithHashtags is an alternative method that searches videos
// by joining with hashtags directly (useful if materialized view is not available)
func (r *VideoRepository) SearchByDescriptionWithHashtags(ctx context.Context, query string, limit, offset int) ([]*models.Video, int64, error) {
	// Sanitize query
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
	searchQuery := strings.Join(strings.Fields(sanitized), " & ")

	// Count query - search in both description and hashtags
	countSQL := `
		SELECT COUNT(DISTINCT v.id) FROM videos v
		LEFT JOIN video_hashtags vh ON v.id = vh.video_id
		LEFT JOIN hashtags h ON vh.hashtag_id = h.id
		WHERE v.visibility = $1 AND v.status = $2 AND v.deleted_at IS NULL
		AND (
			to_tsvector('english', COALESCE(v.description, '')) @@ to_tsquery('english', $3)
			OR to_tsvector('english', COALESCE(h.name, '')) @@ to_tsquery('english', $3)
		)
	`
	var total int64
	if err := r.db.GetContext(ctx, &total, countSQL, models.VideoVisibilityPublic, models.VideoStatusReady, searchQuery); err != nil {
		return nil, 0, fmt.Errorf("failed to count search results: %w", err)
	}

	// Search query with ranking
	sql := `
		SELECT DISTINCT v.* FROM videos v
		LEFT JOIN video_hashtags vh ON v.id = vh.video_id
		LEFT JOIN hashtags h ON vh.hashtag_id = h.id
		WHERE v.visibility = $1 AND v.status = $2 AND v.deleted_at IS NULL
		AND (
			to_tsvector('english', COALESCE(v.description, '')) @@ to_tsquery('english', $3)
			OR to_tsvector('english', COALESCE(h.name, '')) @@ to_tsquery('english', $3)
		)
		ORDER BY 
			-- Boost if hashtag matches (more relevant)
			CASE WHEN to_tsvector('english', COALESCE(h.name, '')) @@ to_tsquery('english', $3) THEN 0 ELSE 1 END,
			-- Text relevance
			ts_rank(to_tsvector('english', COALESCE(v.description, '')), to_tsquery('english', $3)) DESC,
			-- Engagement
			v.view_count DESC,
			-- Recency
			v.published_at DESC NULLS LAST
		LIMIT $4 OFFSET $5
	`

	var videos []*models.Video
	if err := r.db.SelectContext(ctx, &videos, sql, models.VideoVisibilityPublic, models.VideoStatusReady, searchQuery, limit, offset); err != nil {
		return nil, 0, fmt.Errorf("failed to search videos: %w", err)
	}

	return videos, total, nil
}
