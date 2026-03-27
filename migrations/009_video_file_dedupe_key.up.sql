CREATE UNIQUE INDEX IF NOT EXISTS idx_video_files_unique_storage_key
    ON video_files(video_id, file_type, s3_key);
