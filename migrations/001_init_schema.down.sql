-- ============================================================================
-- Video Service: Initial Schema Rollback
-- ============================================================================
-- This rollback script reverses all schema changes from the initial migration
-- ============================================================================

-- Drop search ranking function
DROP FUNCTION IF EXISTS calculate_video_search_rank(tsquery, TEXT, BIGINT, BIGINT, TIMESTAMP WITH TIME ZONE);

-- Drop refresh function
DROP FUNCTION IF EXISTS refresh_video_search_index();

-- Drop materialized view and its indexes
DROP INDEX IF EXISTS idx_video_search_index_fts;
DROP INDEX IF EXISTS idx_video_search_index_id;
DROP INDEX IF EXISTS idx_video_search_index_status_visibility;
DROP MATERIALIZED VIEW IF EXISTS video_search_index;

-- Drop search indexes
DROP INDEX IF EXISTS idx_videos_description_trgm;
DROP INDEX IF EXISTS idx_videos_search_status_visibility_published;
DROP INDEX IF EXISTS idx_videos_search_user_published;
DROP INDEX IF EXISTS idx_videos_search_trending;

-- Drop triggers
DROP TRIGGER IF EXISTS trigger_update_location_geography ON videos;
DROP TRIGGER IF EXISTS trigger_update_sound_count ON videos;
DROP TRIGGER IF EXISTS trigger_increment_sound_count ON videos;
DROP TRIGGER IF EXISTS trigger_decrement_hashtag_count ON video_hashtags;
DROP TRIGGER IF EXISTS trigger_increment_hashtag_count ON video_hashtags;
DROP TRIGGER IF EXISTS update_upload_sessions_updated_at ON upload_sessions;
DROP TRIGGER IF EXISTS update_hashtags_updated_at ON hashtags;
DROP TRIGGER IF EXISTS update_sounds_updated_at ON sounds;
DROP TRIGGER IF EXISTS update_video_files_updated_at ON video_files;
DROP TRIGGER IF EXISTS update_videos_updated_at ON videos;

-- Drop functions
DROP FUNCTION IF EXISTS update_location_geography();
DROP FUNCTION IF EXISTS decrement_sound_use_count();
DROP FUNCTION IF EXISTS increment_sound_use_count();
DROP FUNCTION IF EXISTS decrement_hashtag_use_count();
DROP FUNCTION IF EXISTS increment_hashtag_use_count();
DROP FUNCTION IF EXISTS update_updated_at_column();

-- Drop hashtag improvement indexes
DROP INDEX IF EXISTS idx_video_hashtags_video_created;
DROP INDEX IF EXISTS idx_video_hashtags_hashtag_created;
DROP INDEX IF EXISTS idx_hashtags_name_fts;
DROP INDEX IF EXISTS idx_hashtags_featured;
DROP INDEX IF EXISTS idx_hashtags_category;

-- Drop tables (order matters due to foreign keys)
DROP TABLE IF EXISTS upload_sessions;
DROP TABLE IF EXISTS video_mentions;
DROP TABLE IF EXISTS video_hashtags;
DROP TABLE IF EXISTS hashtags;
DROP TABLE IF EXISTS video_files;

-- Remove FK from sounds before dropping videos
ALTER TABLE sounds DROP CONSTRAINT IF EXISTS fk_sounds_original_video;

DROP TABLE IF EXISTS videos;
DROP TABLE IF EXISTS sounds;

-- Note: Extensions are not dropped (may be used by other tables)
-- DROP EXTENSION IF EXISTS pg_trgm;
-- DROP EXTENSION IF EXISTS postgis;
