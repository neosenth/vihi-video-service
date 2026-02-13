-- Rename videos.description to caption (user-facing text)
-- Drops and recreates description-based indexes and the search materialized view.

-- 1. Drop indexes that reference description
DROP INDEX IF EXISTS idx_videos_description_search;
DROP INDEX IF EXISTS idx_videos_description_trgm;

-- 2. Drop materialized view and its indexes (view references videos.description)
-- In PostgreSQL, DROP INDEX does not use ON clause; index name is sufficient.
DROP INDEX IF EXISTS idx_video_search_index_fts;
DROP INDEX IF EXISTS idx_video_search_index_id;
DROP INDEX IF EXISTS idx_video_search_index_status_visibility;
DROP MATERIALIZED VIEW IF EXISTS video_search_index;

-- 3. Rename column
ALTER TABLE videos RENAME COLUMN description TO caption;

-- 4. Full-text search index on caption
CREATE INDEX idx_videos_caption_search ON videos USING gin(to_tsvector('english', caption));

-- 5. Trigram index on caption (requires pg_trgm extension, created in 001)
CREATE INDEX idx_videos_caption_trgm ON videos USING gin(caption gin_trgm_ops) WHERE caption IS NOT NULL;

-- 6. Recreate materialized view for search (using caption)
CREATE MATERIALIZED VIEW video_search_index AS
SELECT
    v.id,
    v.caption,
    v.user_id,
    v.published_at,
    v.view_count,
    v.like_count,
    v.status,
    v.visibility,
    v.deleted_at,
    COALESCE(v.caption, '') || ' ' || COALESCE(string_agg(DISTINCT h.name, ' '), '') AS searchable_text
FROM videos v
LEFT JOIN video_hashtags vh ON v.id = vh.video_id
LEFT JOIN hashtags h ON vh.hashtag_id = h.id
WHERE v.deleted_at IS NULL
GROUP BY v.id, v.caption, v.user_id, v.published_at,
         v.view_count, v.like_count, v.status, v.visibility, v.deleted_at;

CREATE UNIQUE INDEX idx_video_search_index_id ON video_search_index(id);
CREATE INDEX idx_video_search_index_fts ON video_search_index USING gin(to_tsvector('english', searchable_text));
CREATE INDEX idx_video_search_index_status_visibility ON video_search_index(status, visibility, published_at DESC)
WHERE status = 'ready' AND visibility = 'public';
