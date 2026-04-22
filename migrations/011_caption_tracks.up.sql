CREATE TABLE IF NOT EXISTS caption_tracks (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    video_id UUID NOT NULL REFERENCES videos(id) ON DELETE CASCADE,
    locale VARCHAR(20) NOT NULL,
    is_source BOOLEAN NOT NULL DEFAULT FALSE,
    file_format VARCHAR(20) NOT NULL DEFAULT 'vtt',
    s3_bucket VARCHAR(100) NOT NULL,
    s3_key VARCHAR(500) NOT NULL,
    processing_status VARCHAR(20) NOT NULL DEFAULT 'ready',
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT caption_tracks_video_locale_format_uniq UNIQUE(video_id, locale, file_format)
);

CREATE INDEX IF NOT EXISTS idx_caption_tracks_video_id ON caption_tracks(video_id);
CREATE INDEX IF NOT EXISTS idx_caption_tracks_locale ON caption_tracks(locale);
