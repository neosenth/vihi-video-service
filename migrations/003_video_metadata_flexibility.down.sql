-- ============================================================================
-- Video Metadata Flexibility & Content Hashing (Revert)
-- ============================================================================

-- 1. Drop indexes
DROP INDEX IF EXISTS idx_videos_content_hash;
DROP INDEX IF EXISTS idx_videos_metadata;

-- 2. Drop columns
ALTER TABLE videos 
    DROP COLUMN IF EXISTS content_hash,
    DROP COLUMN IF EXISTS metadata;
