-- ============================================================================
-- vihi-video-service: Schema Rollback
-- ============================================================================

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

-- Drop extension
DROP EXTENSION IF EXISTS postgis;
