-- ============================================================================
-- Video Service: Database Improvements Migration
-- ============================================================================

-- 1. Enable PostGIS extension for location-based queries
CREATE EXTENSION IF NOT EXISTS postgis;

-- 2. Add soft delete column to videos
ALTER TABLE videos ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ;
CREATE INDEX IF NOT EXISTS idx_videos_deleted_at ON videos(deleted_at) WHERE deleted_at IS NOT NULL;

-- 3. Add composite index for feed queries (most common query pattern)
CREATE INDEX IF NOT EXISTS idx_videos_feed ON videos(status, visibility, published_at DESC) 
    WHERE status = 'ready' AND visibility = 'public' AND deleted_at IS NULL;

-- 4. Add index for user feed with soft delete
CREATE INDEX IF NOT EXISTS idx_videos_user_feed ON videos(user_id, published_at DESC) 
    WHERE deleted_at IS NULL;

-- 5. Add original_filename to video_files (store user's filename in DB, not S3)
ALTER TABLE video_files ADD COLUMN IF NOT EXISTS original_filename VARCHAR(255);

-- 6. Add PostGIS geography column for efficient radius queries
ALTER TABLE videos ADD COLUMN IF NOT EXISTS location GEOGRAPHY(POINT, 4326);

-- 7. Create spatial index on geography column
CREATE INDEX IF NOT EXISTS idx_videos_location_geo ON videos USING GIST(location);

-- 8. Migrate existing lat/lng data to geography column
UPDATE videos 
SET location = ST_SetSRID(ST_MakePoint(location_lng, location_lat), 4326)::geography
WHERE location_lat IS NOT NULL 
  AND location_lng IS NOT NULL 
  AND location IS NULL;

-- 9. Create trigger to auto-populate location column on insert/update
CREATE OR REPLACE FUNCTION update_location_geography()
RETURNS TRIGGER AS $$
BEGIN
    IF NEW.location_lat IS NOT NULL AND NEW.location_lng IS NOT NULL THEN
        NEW.location := ST_SetSRID(ST_MakePoint(NEW.location_lng, NEW.location_lat), 4326)::geography;
    ELSE
        NEW.location := NULL;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trigger_update_location_geography ON videos;
CREATE TRIGGER trigger_update_location_geography
    BEFORE INSERT OR UPDATE OF location_lat, location_lng ON videos
    FOR EACH ROW EXECUTE FUNCTION update_location_geography();
