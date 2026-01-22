-- ============================================================================
-- vihi-video-service: Initial Schema Migration
-- ============================================================================
-- Enable PostGIS extension (conditional based on permission)
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_user WHERE usename = current_user AND usesuper = true) THEN
        CREATE EXTENSION IF NOT EXISTS postgis;
    ELSE
        IF NOT EXISTS (SELECT 1 FROM pg_extension WHERE extname = 'postgis') THEN
            RAISE NOTICE 'PostGIS extension not found and user % does not have permissions to create it. Ensure it is installed by an admin.', current_user;
        END IF;
    END IF;
END $$;

-- Create sounds table first (videos reference it)
CREATE TABLE IF NOT EXISTS sounds (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    title VARCHAR(255) NOT NULL,
    artist VARCHAR(255),
    original_video_id UUID,  -- Will add FK after videos table created
    s3_bucket VARCHAR(100) NOT NULL,
    s3_key VARCHAR(500) NOT NULL,
    duration_ms INTEGER,
    use_count BIGINT DEFAULT 0,
    is_original BOOLEAN DEFAULT true,
    cover_url TEXT,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

-- Create indexes for sounds
CREATE INDEX idx_sounds_use_count ON sounds(use_count DESC);
CREATE INDEX idx_sounds_created_at ON sounds(created_at DESC);
CREATE INDEX idx_sounds_title_search ON sounds USING gin(to_tsvector('english', title));

-- Create videos table
CREATE TABLE IF NOT EXISTS videos (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL,
    description TEXT,
    status VARCHAR(20) NOT NULL DEFAULT 'pending',
    visibility VARCHAR(20) NOT NULL DEFAULT 'public',
    duration_ms INTEGER,
    
    -- Sound reference
    sound_id UUID REFERENCES sounds(id) ON DELETE SET NULL,
    sound_start_ms INTEGER DEFAULT 0,
    
    -- Location data
    location_lat DOUBLE PRECISION,
    location_lng DOUBLE PRECISION,
    place_name VARCHAR(255),
    place_id VARCHAR(100),
    
    -- PostGIS geography column for efficient radius queries
    location GEOGRAPHY(POINT, 4326),
    
    -- Soft delete
    deleted_at TIMESTAMPTZ,
    
    -- Stats (eventually consistent, may be updated via cache flush)
    view_count BIGINT DEFAULT 0,
    like_count BIGINT DEFAULT 0,
    comment_count BIGINT DEFAULT 0,
    share_count BIGINT DEFAULT 0,
    save_count BIGINT DEFAULT 0,
    
    -- Timestamps
    published_at TIMESTAMP WITH TIME ZONE,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

-- Create indexes for videos
CREATE INDEX idx_videos_user_id ON videos(user_id);
CREATE INDEX idx_videos_status ON videos(status);
CREATE INDEX idx_videos_visibility ON videos(visibility);
CREATE INDEX idx_videos_sound_id ON videos(sound_id);
CREATE INDEX idx_videos_created_at ON videos(created_at DESC);
CREATE INDEX idx_videos_published_at ON videos(published_at DESC);
CREATE INDEX idx_videos_view_count ON videos(view_count DESC);
CREATE INDEX idx_videos_user_visibility ON videos(user_id, visibility);
CREATE INDEX idx_videos_status_visibility ON videos(status, visibility);
CREATE INDEX idx_videos_description_search ON videos USING gin(to_tsvector('english', description));
CREATE INDEX idx_videos_deleted_at ON videos(deleted_at) WHERE deleted_at IS NOT NULL;

-- Composite index for feed queries (most common query pattern)
CREATE INDEX idx_videos_feed ON videos(status, visibility, published_at DESC) 
    WHERE status = 'ready' AND visibility = 'public' AND deleted_at IS NULL;

-- Index for user feed with soft delete
CREATE INDEX idx_videos_user_feed ON videos(user_id, published_at DESC) 
    WHERE deleted_at IS NULL;

-- Spatial index for location-based queries
CREATE INDEX idx_videos_location ON videos(location_lat, location_lng) 
    WHERE location_lat IS NOT NULL AND location_lng IS NOT NULL;

-- Spatial index on geography column
CREATE INDEX idx_videos_location_geo ON videos USING GIST(location);

-- Add FK from sounds to videos (for original_video_id)
ALTER TABLE sounds 
    ADD CONSTRAINT fk_sounds_original_video 
    FOREIGN KEY (original_video_id) REFERENCES videos(id) ON DELETE SET NULL;

-- Create video_files table for S3 file references
CREATE TABLE IF NOT EXISTS video_files (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    video_id UUID NOT NULL REFERENCES videos(id) ON DELETE CASCADE,
    file_type VARCHAR(20) NOT NULL,  -- 'source', 'hls', 'thumbnail', 'preview'
    quality VARCHAR(20),              -- '1080p', '720p', '480p', 'original'
    s3_bucket VARCHAR(100) NOT NULL,
    s3_key VARCHAR(500) NOT NULL,
    original_filename VARCHAR(255),
    file_size BIGINT,
    mime_type VARCHAR(100),
    width INTEGER,
    height INTEGER,
    bitrate BIGINT,
    processing_status VARCHAR(20) DEFAULT 'pending',
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

-- Create indexes for video_files
CREATE INDEX idx_video_files_video_id ON video_files(video_id);
CREATE INDEX idx_video_files_file_type ON video_files(file_type);
CREATE INDEX idx_video_files_processing_status ON video_files(processing_status);
CREATE UNIQUE INDEX idx_video_files_unique_quality ON video_files(video_id, file_type, quality);

-- Create hashtags table
CREATE TABLE IF NOT EXISTS hashtags (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(100) NOT NULL,
    use_count BIGINT DEFAULT 0,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT hashtags_name_unique UNIQUE (name)
);

-- Create indexes for hashtags
CREATE INDEX idx_hashtags_use_count ON hashtags(use_count DESC);
CREATE INDEX idx_hashtags_name ON hashtags(name);

-- Create video_hashtags junction table
CREATE TABLE IF NOT EXISTS video_hashtags (
    video_id UUID NOT NULL REFERENCES videos(id) ON DELETE CASCADE,
    hashtag_id UUID NOT NULL REFERENCES hashtags(id) ON DELETE CASCADE,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (video_id, hashtag_id)
);

-- Create indexes for video_hashtags
CREATE INDEX idx_video_hashtags_hashtag_id ON video_hashtags(hashtag_id);
CREATE INDEX idx_video_hashtags_created_at ON video_hashtags(created_at DESC);

-- Create video_mentions table (for @mentions in description)
CREATE TABLE IF NOT EXISTS video_mentions (
    video_id UUID NOT NULL REFERENCES videos(id) ON DELETE CASCADE,
    mentioned_user_id UUID NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (video_id, mentioned_user_id)
);

-- Create index for video_mentions
CREATE INDEX idx_video_mentions_user ON video_mentions(mentioned_user_id);

-- Create upload_sessions table for tracking multipart uploads
CREATE TABLE IF NOT EXISTS upload_sessions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    video_id UUID NOT NULL REFERENCES videos(id) ON DELETE CASCADE,
    upload_id VARCHAR(500) NOT NULL,  -- S3 multipart upload ID
    s3_bucket VARCHAR(100) NOT NULL,
    s3_key VARCHAR(500) NOT NULL,
    file_size BIGINT NOT NULL,
    content_type VARCHAR(100) NOT NULL,
    total_parts INTEGER,
    completed_parts INTEGER DEFAULT 0,
    status VARCHAR(20) DEFAULT 'pending',
    expires_at TIMESTAMP WITH TIME ZONE NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

-- Create indexes for upload_sessions
CREATE INDEX idx_upload_sessions_video_id ON upload_sessions(video_id);
CREATE INDEX idx_upload_sessions_status ON upload_sessions(status);
CREATE INDEX idx_upload_sessions_expires_at ON upload_sessions(expires_at);

-- Create updated_at trigger function
CREATE OR REPLACE FUNCTION update_updated_at_column()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = CURRENT_TIMESTAMP;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

-- Create triggers for updated_at
CREATE TRIGGER update_videos_updated_at 
    BEFORE UPDATE ON videos
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

CREATE TRIGGER update_video_files_updated_at 
    BEFORE UPDATE ON video_files
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

CREATE TRIGGER update_sounds_updated_at 
    BEFORE UPDATE ON sounds
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

CREATE TRIGGER update_hashtags_updated_at 
    BEFORE UPDATE ON hashtags
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

CREATE TRIGGER update_upload_sessions_updated_at 
    BEFORE UPDATE ON upload_sessions
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

-- Function to increment hashtag use count
CREATE OR REPLACE FUNCTION increment_hashtag_use_count()
RETURNS TRIGGER AS $$
BEGIN
    UPDATE hashtags SET use_count = use_count + 1 WHERE id = NEW.hashtag_id;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

-- Function to decrement hashtag use count
CREATE OR REPLACE FUNCTION decrement_hashtag_use_count()
RETURNS TRIGGER AS $$
BEGIN
    UPDATE hashtags SET use_count = GREATEST(use_count - 1, 0) WHERE id = OLD.hashtag_id;
    RETURN OLD;
END;
$$ LANGUAGE plpgsql;

-- Triggers for hashtag use count
CREATE TRIGGER trigger_increment_hashtag_count
    AFTER INSERT ON video_hashtags
    FOR EACH ROW EXECUTE FUNCTION increment_hashtag_use_count();

CREATE TRIGGER trigger_decrement_hashtag_count
    AFTER DELETE ON video_hashtags
    FOR EACH ROW EXECUTE FUNCTION decrement_hashtag_use_count();

-- Function to increment sound use count
CREATE OR REPLACE FUNCTION increment_sound_use_count()
RETURNS TRIGGER AS $$
BEGIN
    IF NEW.sound_id IS NOT NULL THEN
        UPDATE sounds SET use_count = use_count + 1 WHERE id = NEW.sound_id;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

-- Function to decrement sound use count
CREATE OR REPLACE FUNCTION decrement_sound_use_count()
RETURNS TRIGGER AS $$
BEGIN
    IF OLD.sound_id IS NOT NULL AND (NEW.sound_id IS NULL OR NEW.sound_id != OLD.sound_id) THEN
        UPDATE sounds SET use_count = GREATEST(use_count - 1, 0) WHERE id = OLD.sound_id;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

-- Triggers for sound use count
CREATE TRIGGER trigger_increment_sound_count
    AFTER INSERT ON videos
    FOR EACH ROW EXECUTE FUNCTION increment_sound_use_count();

CREATE TRIGGER trigger_update_sound_count
    AFTER UPDATE OF sound_id ON videos
    FOR EACH ROW EXECUTE FUNCTION decrement_sound_use_count();

-- Create trigger to auto-populate location column on insert/update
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

CREATE TRIGGER trigger_update_location_geography
    BEFORE INSERT OR UPDATE OF location_lat, location_lng ON videos
    FOR EACH ROW EXECUTE FUNCTION update_location_geography();
