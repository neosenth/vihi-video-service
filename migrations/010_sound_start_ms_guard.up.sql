CREATE OR REPLACE FUNCTION set_video_sound_start_ms_default()
RETURNS trigger AS $$
BEGIN
    IF NEW.sound_start_ms IS NULL THEN
        NEW.sound_start_ms := 0;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_video_sound_start_ms_default ON videos;

CREATE TRIGGER trg_video_sound_start_ms_default
BEFORE INSERT OR UPDATE ON videos
FOR EACH ROW
EXECUTE FUNCTION set_video_sound_start_ms_default();
