-- ============================================================================
-- Video Stats Normalization
-- ============================================================================

-- 1. Create video_stats table
CREATE TABLE IF NOT EXISTS video_stats (
    video_id UUID PRIMARY KEY REFERENCES videos(id) ON DELETE CASCADE,
    view_count BIGINT DEFAULT 0,
    like_count BIGINT DEFAULT 0,
    comment_count BIGINT DEFAULT 0,
    share_count BIGINT DEFAULT 0,
    save_count BIGINT DEFAULT 0,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

-- 2. Migrate existing stats from videos table
INSERT INTO video_stats (video_id, view_count, like_count, comment_count, share_count, save_count)
SELECT id, view_count, like_count, comment_count, share_count, save_count
FROM videos;

-- 3. Add trigger for updated_at
CREATE TRIGGER update_video_stats_updated_at 
    BEFORE UPDATE ON video_stats
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

-- 4. Create trigger to auto-create stats record when video is created
CREATE OR REPLACE FUNCTION create_video_stats_record()
RETURNS TRIGGER AS $$
BEGIN
    INSERT INTO video_stats (video_id) VALUES (NEW.id);
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trigger_create_video_stats
    AFTER INSERT ON videos
    FOR EACH ROW EXECUTE FUNCTION create_video_stats_record();

-- 5. Note: We will keep the columns in videos table for now to avoid breaking existing queries, 
-- but we should update them to be eventually consistent or remove them in a future migration.
-- For now, let's keep them and maybe add triggers to keep them in sync if needed, 
-- but the goal is to move the write-intensive updates to video_stats.
