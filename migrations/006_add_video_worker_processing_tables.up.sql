-- Add video-worker processing tables to shared vihi_video_db
-- These tables are consumed by vihi-video-worker.

CREATE TABLE IF NOT EXISTS processing_jobs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    video_id UUID NOT NULL,
    user_id UUID NOT NULL,

    -- Source file info
    source_bucket VARCHAR(255) NOT NULL,
    source_key VARCHAR(512) NOT NULL,

    -- Processing configuration
    requested_qualities TEXT[] NOT NULL DEFAULT '{1080x1920,720x1280,480x854,360x640}',
    extract_audio BOOLEAN DEFAULT false,
    generate_hls BOOLEAN DEFAULT true,
    generate_preview BOOLEAN DEFAULT true,
    hls_segment_duration INTEGER DEFAULT 4,
    preview_duration INTEGER DEFAULT 5,

    -- Status tracking
    status VARCHAR(50) NOT NULL DEFAULT 'queued',
    progress INTEGER DEFAULT 0 CHECK (progress >= 0 AND progress <= 100),

    -- Worker assignment
    worker_id VARCHAR(255),
    started_at TIMESTAMPTZ,
    completed_at TIMESTAMPTZ,

    -- Error handling
    error_message TEXT,
    error_details JSONB,
    retry_count INTEGER DEFAULT 0,
    max_retries INTEGER DEFAULT 3,

    -- Metadata
    input_file_size BIGINT,
    input_duration_ms INTEGER,
    input_width INTEGER,
    input_height INTEGER,
    input_codec VARCHAR(100),
    input_bitrate BIGINT,

    -- Tracking
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_processing_jobs_video_id ON processing_jobs(video_id);
CREATE INDEX IF NOT EXISTS idx_processing_jobs_status ON processing_jobs(status);
CREATE INDEX IF NOT EXISTS idx_processing_jobs_created_at ON processing_jobs(created_at DESC);
CREATE INDEX IF NOT EXISTS idx_processing_jobs_worker_id ON processing_jobs(worker_id) WHERE worker_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_processing_jobs_user_id ON processing_jobs(user_id);

CREATE TABLE IF NOT EXISTS processing_tasks (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    job_id UUID NOT NULL,

    -- Task info
    task_type VARCHAR(50) NOT NULL,
    task_name VARCHAR(255) NOT NULL,
    status VARCHAR(50) NOT NULL DEFAULT 'pending',
    progress INTEGER DEFAULT 0 CHECK (progress >= 0 AND progress <= 100),

    -- Task details
    input_path TEXT,
    output_path TEXT,
    parameters JSONB,

    -- Transcode-specific fields
    quality VARCHAR(50),
    target_width INTEGER,
    target_height INTEGER,
    target_bitrate INTEGER,
    is_preview_clip BOOLEAN DEFAULT false,

    -- Result info
    output_bucket VARCHAR(255),
    output_key VARCHAR(512),
    output_file_size BIGINT,

    -- Error handling
    error_message TEXT,
    error_details JSONB,
    retry_count INTEGER DEFAULT 0,

    -- Timing
    started_at TIMESTAMPTZ,
    completed_at TIMESTAMPTZ,
    duration_ms INTEGER,

    -- Tracking
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1
        FROM pg_constraint
        WHERE conname = 'fk_processing_tasks_job_id'
    ) THEN
        ALTER TABLE processing_tasks
        ADD CONSTRAINT fk_processing_tasks_job_id
        FOREIGN KEY (job_id) REFERENCES processing_jobs(id) ON DELETE CASCADE;
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS idx_processing_tasks_job_id ON processing_tasks(job_id);
CREATE INDEX IF NOT EXISTS idx_processing_tasks_status ON processing_tasks(status);
CREATE INDEX IF NOT EXISTS idx_processing_tasks_task_type ON processing_tasks(task_type);

CREATE TABLE IF NOT EXISTS processing_metrics (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    job_id UUID NOT NULL,

    -- Processing metrics
    total_duration_ms INTEGER DEFAULT 0,
    validation_duration_ms INTEGER DEFAULT 0,
    metadata_duration_ms INTEGER DEFAULT 0,
    transcode_duration_ms INTEGER DEFAULT 0,
    thumbnail_duration_ms INTEGER DEFAULT 0,
    hls_duration_ms INTEGER DEFAULT 0,
    upload_duration_ms INTEGER DEFAULT 0,

    -- File metrics
    input_file_size BIGINT DEFAULT 0,
    output_file_size BIGINT DEFAULT 0,
    compression_ratio FLOAT DEFAULT 0.0,

    -- Output counts
    qualities_generated INTEGER DEFAULT 0,
    thumbnails_generated INTEGER DEFAULT 0,
    preview_clips_generated INTEGER DEFAULT 0,
    hls_segment_count INTEGER DEFAULT 0,

    -- FFmpeg metrics
    ffmpeg_calls INTEGER DEFAULT 0,
    ffmpeg_total_time_ms INTEGER DEFAULT 0,
    ffmpeg_avg_time_ms INTEGER DEFAULT 0,

    -- Error metrics
    tasks_total INTEGER DEFAULT 0,
    tasks_completed INTEGER DEFAULT 0,
    tasks_failed INTEGER DEFAULT 0,
    tasks_skipped INTEGER DEFAULT 0,

    -- Tracking
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1
        FROM pg_constraint
        WHERE conname = 'fk_processing_metrics_job_id'
    ) THEN
        ALTER TABLE processing_metrics
        ADD CONSTRAINT fk_processing_metrics_job_id
        FOREIGN KEY (job_id) REFERENCES processing_jobs(id) ON DELETE CASCADE;
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS idx_processing_metrics_job_id ON processing_metrics(job_id);

COMMENT ON TABLE processing_jobs IS 'Video processing jobs for transcoding and media generation';
COMMENT ON TABLE processing_tasks IS 'Individual tasks within a processing job';
COMMENT ON TABLE processing_metrics IS 'Performance metrics for processing jobs';

COMMENT ON COLUMN processing_jobs.status IS 'Job status: queued, processing, completed, failed, cancelled';
COMMENT ON COLUMN processing_tasks.task_type IS 'Task type: validation, metadata, thumbnail, transcode, audio, hls, preview, upload';
COMMENT ON COLUMN processing_tasks.status IS 'Task status: pending, processing, completed, failed, skipped';
