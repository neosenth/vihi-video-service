-- Add is_job flag for gig economy job postings (vihi-job-service)
ALTER TABLE videos ADD COLUMN IF NOT EXISTS is_job BOOLEAN NOT NULL DEFAULT false;
CREATE INDEX IF NOT EXISTS idx_videos_is_job ON videos(is_job) WHERE is_job = true;
