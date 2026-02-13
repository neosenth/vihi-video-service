-- Revert caption back to description

DROP INDEX IF EXISTS idx_videos_caption_search;
DROP INDEX IF EXISTS idx_videos_caption_trgm;

DROP INDEX IF EXISTS idx_video_search_index_fts ON video_search_index;
DROP INDEX IF EXISTS idx_video_search_index_id ON video_search_index;
DROP INDEX IF EXISTS idx_video_search_index_status_visibility ON video_search_index;
DROP MATERIALIZED VIEW IF EXISTS video_search_index;

ALTER TABLE videos RENAME COLUMN caption TO description;

CREATE INDEX idx_videos_description_search ON videos USING gin(to_tsvector('english', description));
CREATE INDEX idx_videos_description_trgm ON videos USING gin(description gin_trgm_ops) WHERE description IS NOT NULL;

CREATE MATERIALIZED VIEW video_search_index AS
SELECT
    v.id,
    v.description,
    v.user_id,
    v.published_at,
    v.view_count,
    v.like_count,
    v.status,
    v.visibility,
    v.deleted_at,
    COALESCE(v.description, '') || ' ' || COALESCE(string_agg(DISTINCT h.name, ' '), '') AS searchable_text
FROM videos v
LEFT JOIN video_hashtags vh ON v.id = vh.video_id
LEFT JOIN hashtags h ON vh.hashtag_id = h.id
WHERE v.deleted_at IS NULL
GROUP BY v.id, v.description, v.user_id, v.published_at,
         v.view_count, v.like_count, v.status, v.visibility, v.deleted_at;

CREATE UNIQUE INDEX idx_video_search_index_id ON video_search_index(id);
CREATE INDEX idx_video_search_index_fts ON video_search_index USING gin(to_tsvector('english', searchable_text));
CREATE INDEX idx_video_search_index_status_visibility ON video_search_index(status, visibility, published_at DESC)
WHERE status = 'ready' AND visibility = 'public';
