-- ============================================================================
-- Video Service: Rollback Database Improvements
-- ============================================================================

-- 1. Drop trigger for location geography
DROP TRIGGER IF EXISTS trigger_update_location_geography ON videos;
DROP FUNCTION IF EXISTS update_location_geography();

-- 2. Drop spatial index
DROP INDEX IF EXISTS idx_videos_location_geo;

-- 3. Drop geography column
ALTER TABLE videos DROP COLUMN IF EXISTS location;

-- 4. Drop original_filename column
ALTER TABLE video_files DROP COLUMN IF EXISTS original_filename;

-- 5. Drop user feed index
DROP INDEX IF EXISTS idx_videos_user_feed;

-- 6. Drop feed index
DROP INDEX IF EXISTS idx_videos_feed;

-- 7. Drop soft delete index
DROP INDEX IF EXISTS idx_videos_deleted_at;

-- 8. Drop soft delete column
ALTER TABLE videos DROP COLUMN IF EXISTS deleted_at;

-- Note: We don't drop PostGIS extension as other things might depend on it
