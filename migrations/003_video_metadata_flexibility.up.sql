-- ============================================================================
-- Video Metadata Flexibility & Content Hashing
-- ============================================================================

-- 1. Add metadata and content_hash columns to videos table
ALTER TABLE videos 
    ADD COLUMN IF NOT EXISTS metadata JSONB DEFAULT '{}'::jsonb,
    ADD COLUMN IF NOT EXISTS content_hash VARCHAR(500);

-- 2. Create GIN index for efficient JSONB querying
CREATE INDEX IF NOT EXISTS idx_videos_metadata ON videos USING GIN (metadata);

-- 3. Create index for content_hash to facilitate duplicate detection
CREATE INDEX IF NOT EXISTS idx_videos_content_hash ON videos(content_hash) WHERE content_hash IS NOT NULL;

-- 4. Update the materialized view for search to include metadata if needed
-- (Optional: only if we want to search within the metadata)
-- For now, we will leave the materialized view as is to keep it simple.
