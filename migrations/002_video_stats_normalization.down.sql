-- ============================================================================
-- Video Stats Normalization (Revert)
-- ============================================================================

-- 1. Sync stats back to videos table (in case they were updated in video_stats)
UPDATE videos v
SET 
    view_count = vs.view_count,
    like_count = vs.like_count,
    comment_count = vs.comment_count,
    share_count = vs.share_count,
    save_count = vs.save_count
FROM video_stats vs
WHERE v.id = vs.video_id;

-- 2. Drop trigger for auto-creation
DROP TRIGGER IF EXISTS trigger_create_video_stats ON videos;

-- 3. Drop function for auto-creation
DROP FUNCTION IF EXISTS create_video_stats_record();

-- 4. Drop table (cascades trigger on itself)
DROP TABLE IF EXISTS video_stats;
