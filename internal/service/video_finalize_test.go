package service

import (
	"testing"

	"vihi-video-service/internal/models"
)

func TestReadyFilesContainMasterManifest(t *testing.T) {
	t.Parallel()

	files := []*models.VideoFile{
		{
			FileType:         models.FileTypeHLS,
			S3Key:            "videos/u/v/hls/master.m3u8",
			ProcessingStatus: models.ProcessingStatusCompleted,
		},
		{
			FileType:         models.FileTypeThumbnail,
			S3Key:            "videos/u/v/thumb.jpg",
			ProcessingStatus: models.ProcessingStatusCompleted,
		},
	}

	if !readyFilesContainMasterManifest(files) {
		t.Fatal("expected master manifest to be detected")
	}
}

func TestReadyFilesContainMasterManifest_IgnoresVariantsAndIncompleteFiles(t *testing.T) {
	t.Parallel()

	files := []*models.VideoFile{
		{
			FileType:         models.FileTypeHLS,
			S3Key:            "videos/u/v/hls/720p.m3u8",
			ProcessingStatus: models.ProcessingStatusCompleted,
		},
		{
			FileType:         models.FileTypeHLS,
			S3Key:            "videos/u/v/hls/master.m3u8",
			ProcessingStatus: models.ProcessingStatusProcessing,
		},
	}

	if readyFilesContainMasterManifest(files) {
		t.Fatal("expected incomplete or variant playlists to be ignored")
	}
}

func TestAddVideoInputsContainMasterManifest(t *testing.T) {
	t.Parallel()

	files := []AddVideoFileInput{
		{FileType: models.FileTypeHLS, S3Key: "videos/u/v/hls/main.m3u8"},
		{FileType: models.FileTypeThumbnail, S3Key: "videos/u/v/thumb.jpg"},
	}

	if !addVideoInputsContainMasterManifest(files) {
		t.Fatal("expected add inputs to require a master manifest")
	}
}

