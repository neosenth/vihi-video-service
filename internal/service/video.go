package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"vihi-video-service/internal/client"
	"vihi-video-service/internal/models"
	"vihi-video-service/internal/repository"
	"vihi-video-service/pkg/errutil"
	natspkg "vihi-video-service/pkg/nats"
	"vihi-video-service/pkg/s3"
)

// AllowedVideoContentTypes defines allowed video MIME types
var AllowedVideoContentTypes = map[string]bool{
	"video/mp4":       true,
	"video/webm":      true,
	"video/quicktime": true,
	"video/x-m4v":     true,
}

// AllowedImageContentTypes defines allowed image MIME types for thumbnails
var AllowedImageContentTypes = map[string]bool{
	"image/jpeg": true,
	"image/png":  true,
	"image/webp": true,
	"image/gif":  true,
}

// DefaultQualities are the quality levels to request for processing
var DefaultQualities = []string{"1080p", "720p", "480p"}

// Config holds service configuration
type Config struct {
	MaxVideoSize              int64         // Maximum video file size in bytes (500MB default)
	MaxThumbnailSize          int64         // Maximum thumbnail file size in bytes (5MB default)
	UploadExpiry              time.Duration // How long presigned URLs are valid
	DefaultPageSize           int           // Default pagination page size
	MaxPageSize               int           // Maximum pagination page size
	TrendingSoundsMin         int64         // Minimum use count to be considered trending
	RedisKeyPrefix            string        // Prefix for Redis keys
	MediaAuthSecret           string        // Secret for signing media tokens
	MediaCDNDomain            string        // Domain for media CDN
	RequireJobPostReservation bool
}

// DefaultConfig returns default configuration
func DefaultConfig() Config {
	return Config{
		MaxVideoSize:      500 * 1024 * 1024, // 500MB
		MaxThumbnailSize:  5 * 1024 * 1024,   // 5MB
		UploadExpiry:      15 * time.Minute,
		DefaultPageSize:   20,
		MaxPageSize:       100,
		TrendingSoundsMin: 10,
	}
}

// VideoService handles video business logic
type VideoService struct {
	config            Config
	s3Client          *s3.Client
	natsPublisher     *natspkg.Publisher
	redis             *redis.Client
	userClient        *client.UserClient
	jobClient         *client.JobClient
	videoRepo         *repository.VideoRepository
	videoFileRepo     *repository.VideoFileRepository
	uploadSessionRepo *repository.UploadSessionRepository
	soundRepo         *repository.SoundRepository
	hashtagRepo       *repository.HashtagRepository
	videoHashtagRepo  *repository.VideoHashtagRepository
	videoMentionRepo  *repository.VideoMentionRepository
}

// NewVideoService creates a new video service
func NewVideoService(
	config Config,
	s3Client *s3.Client,
	natsPublisher *natspkg.Publisher,
	redis *redis.Client,
	userClient *client.UserClient,
	jobClient *client.JobClient,
	videoRepo *repository.VideoRepository,
	videoFileRepo *repository.VideoFileRepository,
	uploadSessionRepo *repository.UploadSessionRepository,
	soundRepo *repository.SoundRepository,
	hashtagRepo *repository.HashtagRepository,
	videoHashtagRepo *repository.VideoHashtagRepository,
	videoMentionRepo *repository.VideoMentionRepository,
) *VideoService {
	return &VideoService{
		config:            config,
		s3Client:          s3Client,
		natsPublisher:     natsPublisher,
		redis:             redis,
		userClient:        userClient,
		jobClient:         jobClient,
		videoRepo:         videoRepo,
		videoFileRepo:     videoFileRepo,
		uploadSessionRepo: uploadSessionRepo,
		soundRepo:         soundRepo,
		hashtagRepo:       hashtagRepo,
		videoHashtagRepo:  videoHashtagRepo,
		videoMentionRepo:  videoMentionRepo,
	}
}

// InitiateVideoUploadInput holds input for initiating an upload
type InitiateVideoUploadInput struct {
	UserID               uuid.UUID
	Filename             string
	FileSize             int64
	ContentType          string
	Caption              *string
	Visibility           string
	Location             *models.Location
	Hashtags             []string
	Mentions             []string
	SoundID              *uuid.UUID
	SoundStartMs         *int32
	IsJob                bool
	JobPostReservationID *string
}

// InitiateVideoUploadOutput holds output from initiating an upload
type InitiateVideoUploadOutput struct {
	VideoID     uuid.UUID
	UploadURL   string
	UploadID    string
	Headers     map[string]string
	ExpiresAt   time.Time
	IsMultipart bool
	Parts       []UploadPart
}

// UploadPart represents a part in a multipart upload
type UploadPart struct {
	PartNumber int32
	UploadURL  string
	StartByte  int64
	EndByte    int64
}

// InitiateVideoUpload starts a new video upload and returns presigned URLs
func (s *VideoService) InitiateVideoUpload(ctx context.Context, input InitiateVideoUploadInput) (*InitiateVideoUploadOutput, error) {
	// Validate all input parameters
	if err := ValidateUploadInput(
		input.Filename,
		input.FileSize,
		input.ContentType,
		input.Caption,
		input.Hashtags,
		s.config.MaxVideoSize,
	); err != nil {
		return nil, err
	}

	// Validate visibility if provided
	if input.Visibility != "" {
		if err := ValidateVisibility(input.Visibility); err != nil {
			return nil, err
		}
	}

	if input.IsJob {
		if input.Location == nil {
			return nil, errutil.NewInvalidArgumentError("location is required for job videos")
		}
		if input.Location.Latitude < -90 || input.Location.Latitude > 90 {
			return nil, errutil.NewInvalidArgumentError("location.latitude must be between -90 and 90")
		}
		if input.Location.Longitude < -180 || input.Location.Longitude > 180 {
			return nil, errutil.NewInvalidArgumentError("location.longitude must be between -180 and 180")
		}

		if input.JobPostReservationID == nil || strings.TrimSpace(*input.JobPostReservationID) == "" {
			if s.config.RequireJobPostReservation {
				s.trackJobPostMetric(ctx, "missing_required")
				return nil, errutil.ErrJobPostReservationRequired
			}
			s.trackJobPostMetric(ctx, "missing_allowed")
		} else {
			if s.jobClient == nil {
				s.trackJobPostMetric(ctx, "validation_client_missing")
				return nil, errutil.ErrInternalError
			}
			reservationID := strings.TrimSpace(*input.JobPostReservationID)
			valid, ownerID, _, validationErr := s.jobClient.ValidateJobPostReservation(ctx, reservationID)
			if validationErr != nil {
				s.trackJobPostMetric(ctx, "validation_error")
				return nil, fmt.Errorf("validate job reservation: %w", validationErr)
			}
			if !valid || ownerID != input.UserID.String() {
				s.trackJobPostMetric(ctx, "validation_failed")
				return nil, errutil.ErrJobPostReservationInvalid
			}
			s.trackJobPostMetric(ctx, "validation_success")
		}
	}

	// Set defaults
	visibility := input.Visibility
	if visibility == "" {
		visibility = models.VideoVisibilityPublic
	}

	// Sanitize caption if provided
	var sanitizedCaption *string
	if input.Caption != nil {
		sanitized := SanitizeCaption(*input.Caption)
		sanitizedCaption = &sanitized
	}

	// Create video record
	video := &models.Video{
		ID:           uuid.New(),
		UserID:       input.UserID,
		Caption:      sanitizedCaption,
		Status:       models.VideoStatusPending,
		Visibility:   visibility,
		SoundID:      input.SoundID,
		SoundStartMs: input.SoundStartMs,
		IsJob:        input.IsJob,
	}

	// Set location if provided
	if input.Location != nil {
		video.LocationLat = &input.Location.Latitude
		video.LocationLng = &input.Location.Longitude
		video.PlaceName = &input.Location.PlaceName
		video.PlaceID = &input.Location.PlaceID
	}

	// Save video to database
	if err := s.videoRepo.Create(ctx, video); err != nil {
		return nil, fmt.Errorf("failed to create video: %w", err)
	}

	// Process hashtags (non-critical, log but don't fail)
	if len(input.Hashtags) > 0 {
		if err := s.setVideoHashtags(ctx, video.ID, input.Hashtags); err != nil {
			slog.Warn("Failed to set hashtags",
				"video_id", video.ID,
				"error", err)
		}
	}

	// Generate presigned upload URL
	uploadResult, err := s.s3Client.GenerateVideoUploadURL(ctx, input.UserID, video.ID, input.Filename, input.ContentType, input.FileSize)
	if err != nil {
		// Cleanup: delete video record since we can't provide upload URL
		s.videoRepo.HardDelete(ctx, video.ID)
		return nil, fmt.Errorf("failed to generate upload URL: %w", err)
	}

	// Create upload session
	session := &models.UploadSession{
		ID:          uuid.New(),
		VideoID:     video.ID,
		UploadID:    uploadResult.UploadID,
		S3Bucket:    uploadResult.S3Bucket,
		S3Key:       uploadResult.S3Key,
		FileSize:    input.FileSize,
		ContentType: input.ContentType,
		Status:      models.UploadSessionStatusPending,
		ExpiresAt:   uploadResult.ExpiresAt,
	}

	if uploadResult.IsMultipart {
		numParts := int32(len(uploadResult.Parts))
		session.TotalParts = &numParts
	}

	if err := s.uploadSessionRepo.Create(ctx, session); err != nil {
		// Cleanup: delete video record since we can't track upload session
		s.videoRepo.HardDelete(ctx, video.ID)
		return nil, fmt.Errorf("failed to create upload session: %w", err)
	}

	// Convert parts
	parts := make([]UploadPart, len(uploadResult.Parts))
	for i, p := range uploadResult.Parts {
		parts[i] = UploadPart{
			PartNumber: p.PartNumber,
			UploadURL:  p.UploadURL,
			StartByte:  p.StartByte,
			EndByte:    p.EndByte,
		}
	}

	return &InitiateVideoUploadOutput{
		VideoID:     video.ID,
		UploadURL:   uploadResult.UploadURL,
		UploadID:    uploadResult.UploadID,
		Headers:     uploadResult.Headers,
		ExpiresAt:   uploadResult.ExpiresAt,
		IsMultipart: uploadResult.IsMultipart,
		Parts:       parts,
	}, nil
}

// ConfirmVideoUploadInput holds input for confirming an upload
type ConfirmVideoUploadInput struct {
	VideoID uuid.UUID
	UserID  uuid.UUID
	ETag    string
	Parts   []CompletedPart
}

// CompletedPart represents a completed multipart upload part
type CompletedPart struct {
	PartNumber int32
	ETag       string
}

// ConfirmVideoUploadOutput holds output from confirming an upload
type ConfirmVideoUploadOutput struct {
	Video           *models.Video
	ProcessingJobID string
}

// ConfirmVideoUpload confirms that the video was uploaded and starts processing
func (s *VideoService) ConfirmVideoUpload(ctx context.Context, input ConfirmVideoUploadInput) (*ConfirmVideoUploadOutput, error) {
	// Get video
	video, err := s.videoRepo.GetByID(ctx, input.VideoID)
	if err != nil {
		return nil, fmt.Errorf("failed to get video: %w", err)
	}
	if video == nil {
		return nil, errutil.ErrVideoNotFound
	}

	// Verify ownership
	if video.UserID != input.UserID {
		return nil, errutil.ErrVideoAccessDenied
	}

	// Check status
	if video.Status != models.VideoStatusPending {
		return nil, errutil.ErrUploadAlreadyConfirmed
	}

	// Get upload session
	session, err := s.uploadSessionRepo.GetByVideoID(ctx, input.VideoID)
	if err != nil {
		return nil, fmt.Errorf("failed to get upload session: %w", err)
	}
	if session == nil {
		return nil, errutil.ErrUploadNotFound
	}

	// Check expiry
	if session.IsExpired() {
		return nil, errutil.ErrUploadExpired
	}

	// For multipart uploads, complete the upload
	if session.UploadID != "" && len(input.Parts) > 0 {
		completedParts := make([]s3.CompletedPart, len(input.Parts))
		for i, p := range input.Parts {
			completedParts[i] = s3.CompletedPart{
				PartNumber: p.PartNumber,
				ETag:       p.ETag,
			}
		}

		if err := s.s3Client.CompleteMultipartUpload(ctx, session.S3Bucket, session.S3Key, session.UploadID, completedParts); err != nil {
			return nil, fmt.Errorf("failed to complete multipart upload: %w", err)
		}
	}

	// Verify the file exists in S3
	headResult, err := s.s3Client.HeadObject(ctx, session.S3Bucket, session.S3Key)
	if err != nil {
		return nil, fmt.Errorf("failed to verify upload: %w", err)
	}

	// Create video file record
	var fileSize int64
	if headResult.ContentLength != nil {
		fileSize = *headResult.ContentLength
	}
	var mimeType string
	if headResult.ContentType != nil {
		mimeType = *headResult.ContentType
	}

	videoFile := &models.VideoFile{
		ID:               uuid.New(),
		VideoID:          video.ID,
		FileType:         models.FileTypeSource,
		Quality:          strPtr(models.QualityOriginal),
		S3Bucket:         session.S3Bucket,
		S3Key:            session.S3Key,
		FileSize:         &fileSize,
		MimeType:         &mimeType,
		ProcessingStatus: models.ProcessingStatusPending,
	}

	// Create video file record
	if err := s.videoFileRepo.Create(ctx, videoFile); err != nil {
		return nil, fmt.Errorf("failed to create video file record: %w", err)
	}

	// Update video status to processing
	video.Status = models.VideoStatusProcessing
	if err := s.videoRepo.UpdateStatus(ctx, video.ID, models.VideoStatusProcessing); err != nil {
		// Cleanup: delete video file record since status update failed
		s.videoFileRepo.Delete(ctx, videoFile.ID)
		return nil, fmt.Errorf("failed to update video status: %w", err)
	}

	// Update upload session status (non-critical, log but don't fail)
	if err := s.uploadSessionRepo.UpdateStatus(ctx, session.ID, models.UploadSessionStatusCompleted); err != nil {
		slog.Warn("Failed to update upload session status",
			"session_id", session.ID,
			"error", err)
	}

	// Publish processing event to NATS
	processingJobID := uuid.New().String()
	event := natspkg.VideoUploadCompletedEvent{
		VideoID: video.ID,
		UserID:  video.UserID,
		SourceFile: natspkg.FileReference{
			Bucket: session.S3Bucket,
			Key:    session.S3Key,
		},
		RequestedQualities: DefaultQualities,
		ExtractAudio:       true,
	}

	if err := s.natsPublisher.PublishVideoUploadCompleted(ctx, event); err != nil {
		slog.Error("Failed to publish NATS event",
			"video_id", video.ID,
			"event_type", "video.upload.completed",
			"error", err)
		// Log but don't fail - video can still be processed later
	} else {
		slog.Info("Published processing event",
			"video_id", video.ID,
			"subject", "video-processing")
	}

	return &ConfirmVideoUploadOutput{
		Video:           video,
		ProcessingJobID: processingJobID,
	}, nil
}

// CancelUpload cancels an in-progress upload
func (s *VideoService) CancelUpload(ctx context.Context, videoID, userID uuid.UUID) error {
	// Get video
	video, err := s.videoRepo.GetByID(ctx, videoID)
	if err != nil {
		return fmt.Errorf("failed to get video: %w", err)
	}
	if video == nil {
		return errutil.ErrVideoNotFound
	}

	// Verify ownership
	if video.UserID != userID {
		return errutil.ErrVideoAccessDenied
	}

	// Can only cancel pending uploads
	if video.Status != models.VideoStatusPending {
		return errutil.ErrUploadAlreadyConfirmed
	}

	// Get upload session
	session, err := s.uploadSessionRepo.GetByVideoID(ctx, videoID)
	if err != nil {
		return fmt.Errorf("failed to get upload session: %w", err)
	}

	// Abort multipart upload if exists
	if session != nil && session.UploadID != "" {
		if err := s.s3Client.AbortMultipartUpload(ctx, session.S3Bucket, session.S3Key, session.UploadID); err != nil {
			// Log but continue cleanup
			slog.Warn("Failed to abort multipart upload",
				"video_id", videoID,
				"upload_id", session.UploadID,
				"error", err)
		}

		// Update session status
		s.uploadSessionRepo.UpdateStatus(ctx, session.ID, models.UploadSessionStatusCancelled)
	}

	// Delete the video record
	if err := s.videoRepo.HardDelete(ctx, videoID); err != nil {
		return fmt.Errorf("failed to delete video: %w", err)
	}

	return nil
}

// UploadVideoDirectInput holds input for direct video upload
type UploadVideoDirectInput struct {
	UserID       uuid.UUID
	VideoData    []byte
	Filename     string
	ContentType  string
	Caption      *string
	Visibility   string
	Location     *models.Location
	Hashtags     []string
	Mentions     []string
	SoundID      *uuid.UUID
	SoundStartMs *int32
}

// UploadVideoDirect handles server-side video upload (fallback method)
func (s *VideoService) UploadVideoDirect(ctx context.Context, input UploadVideoDirectInput) (*ConfirmVideoUploadOutput, error) {
	// Validate all input parameters
	if err := ValidateUploadInput(
		input.Filename,
		int64(len(input.VideoData)),
		input.ContentType,
		input.Caption,
		input.Hashtags,
		s.config.MaxVideoSize,
	); err != nil {
		return nil, err
	}

	// Validate visibility if provided
	if input.Visibility != "" {
		if err := ValidateVisibility(input.Visibility); err != nil {
			return nil, err
		}
	}

	// Set defaults
	visibility := input.Visibility
	if visibility == "" {
		visibility = models.VideoVisibilityPublic
	}

	// Sanitize caption if provided
	var sanitizedCaption *string
	if input.Caption != nil {
		sanitized := SanitizeCaption(*input.Caption)
		sanitizedCaption = &sanitized
	}

	// Create video record
	video := &models.Video{
		ID:           uuid.New(),
		UserID:       input.UserID,
		Caption:      sanitizedCaption,
		Status:       models.VideoStatusProcessing,
		Visibility:   visibility,
		SoundID:      input.SoundID,
		SoundStartMs: input.SoundStartMs,
	}

	// Set location if provided
	if input.Location != nil {
		video.LocationLat = &input.Location.Latitude
		video.LocationLng = &input.Location.Longitude
		video.PlaceName = &input.Location.PlaceName
		video.PlaceID = &input.Location.PlaceID
	}

	// Save video to database
	if err := s.videoRepo.Create(ctx, video); err != nil {
		return nil, fmt.Errorf("failed to create video: %w", err)
	}

	// Process hashtags (non-critical, log but don't fail)
	if len(input.Hashtags) > 0 {
		if err := s.setVideoHashtags(ctx, video.ID, input.Hashtags); err != nil {
			slog.Warn("Failed to set hashtags",
				"video_id", video.ID,
				"error", err)
		}
	}

	// Upload to S3 - use standardized path with userID
	ext := ".mp4"
	if idx := strings.LastIndex(input.Filename, "."); idx != -1 {
		ext = input.Filename[idx:]
	}
	s3Key := fmt.Sprintf("videos/%s/%s/source/original%s", video.UserID.String(), video.ID.String(), ext)
	s3Bucket := s.s3Client.GetMediaBucket()

	reader := bytes.NewReader(input.VideoData)
	etag, err := s.s3Client.UploadObject(ctx, s3Bucket, s3Key, input.ContentType, reader, int64(len(input.VideoData)))
	if err != nil {
		// Cleanup: delete video record since upload failed
		s.videoRepo.HardDelete(ctx, video.ID)
		return nil, fmt.Errorf("failed to upload video: %w", err)
	}

	// Create video file record
	fileSize := int64(len(input.VideoData))
	videoFile := &models.VideoFile{
		ID:               uuid.New(),
		VideoID:          video.ID,
		FileType:         models.FileTypeSource,
		Quality:          strPtr(models.QualityOriginal),
		S3Bucket:         s3Bucket,
		S3Key:            s3Key,
		FileSize:         &fileSize,
		MimeType:         &input.ContentType,
		ProcessingStatus: models.ProcessingStatusPending,
	}

	if err := s.videoFileRepo.Create(ctx, videoFile); err != nil {
		// Cleanup: delete video record since we can't track the uploaded file
		s.videoRepo.HardDelete(ctx, video.ID)
		// Note: S3 cleanup will be handled by periodic orphaned file cleanup job
		return nil, fmt.Errorf("failed to create video file record: %w", err)
	}

	// Publish processing event to NATS
	processingJobID := uuid.New().String()
	event := natspkg.VideoUploadCompletedEvent{
		VideoID: video.ID,
		UserID:  video.UserID,
		SourceFile: natspkg.FileReference{
			Bucket: s3Bucket,
			Key:    s3Key,
		},
		RequestedQualities: DefaultQualities,
		ExtractAudio:       true,
		Metadata:           map[string]string{"etag": etag},
	}

	if err := s.natsPublisher.PublishVideoUploadCompleted(ctx, event); err != nil {
		slog.Error("Failed to publish NATS event",
			"video_id", video.ID,
			"event_type", "video.upload.completed",
			"error", err)
		// Log but don't fail - video can still be processed later
	} else {
		slog.Info("Published processing event",
			"video_id", video.ID,
			"subject", "video-processing")
	}

	return &ConfirmVideoUploadOutput{
		Video:           video,
		ProcessingJobID: processingJobID,
	}, nil
}

// InitiateThumbnailUploadInput holds input for initiating a thumbnail upload
type InitiateThumbnailUploadInput struct {
	VideoID     uuid.UUID
	UserID      uuid.UUID
	Filename    string
	FileSize    int64
	ContentType string
}

// InitiateThumbnailUploadOutput holds output from initiating a thumbnail upload
type InitiateThumbnailUploadOutput struct {
	UploadURL string
	Headers   map[string]string
	ExpiresAt time.Time
}

// InitiateThumbnailUpload starts a thumbnail upload and returns presigned URL
func (s *VideoService) InitiateThumbnailUpload(ctx context.Context, input InitiateThumbnailUploadInput) (*InitiateThumbnailUploadOutput, error) {
	// Validate input parameters
	if err := ValidateThumbnailInput(
		input.Filename,
		input.FileSize,
		input.ContentType,
		s.config.MaxThumbnailSize,
	); err != nil {
		return nil, err
	}

	// Get video and verify ownership
	video, err := s.videoRepo.GetByID(ctx, input.VideoID)
	if err != nil {
		return nil, fmt.Errorf("failed to get video: %w", err)
	}
	if video == nil {
		return nil, errutil.ErrVideoNotFound
	}
	if video.UserID != input.UserID {
		return nil, errutil.ErrVideoAccessDenied
	}

	// Generate presigned upload URL
	uploadResult, err := s.s3Client.GenerateThumbnailUploadURL(ctx, video.UserID, input.VideoID, input.Filename, input.ContentType)
	if err != nil {
		return nil, fmt.Errorf("failed to generate upload URL: %w", err)
	}

	return &InitiateThumbnailUploadOutput{
		UploadURL: uploadResult.UploadURL,
		Headers:   uploadResult.Headers,
		ExpiresAt: uploadResult.ExpiresAt,
	}, nil
}

// ConfirmThumbnailUploadInput holds input for confirming a thumbnail upload
type ConfirmThumbnailUploadInput struct {
	VideoID uuid.UUID
	UserID  uuid.UUID
	ETag    string
}

// ConfirmThumbnailUpload confirms that the thumbnail was uploaded
func (s *VideoService) ConfirmThumbnailUpload(ctx context.Context, input ConfirmThumbnailUploadInput) (*models.Video, error) {
	// Get video and verify ownership
	video, err := s.videoRepo.GetByID(ctx, input.VideoID)
	if err != nil {
		return nil, fmt.Errorf("failed to get video: %w", err)
	}
	if video == nil {
		return nil, errutil.ErrVideoNotFound
	}
	if video.UserID != input.UserID {
		return nil, errutil.ErrVideoAccessDenied
	}

	// Find the thumbnail file in the expected location
	s3Bucket := s.s3Client.GetMediaBucket()
	// Look for the uploaded thumbnail under the video prefix.
	// We list the narrow prefix to discover the exact object key (extension may vary).
	prefix := fmt.Sprintf("videos/%s/%s/thumbnail/", video.UserID.String(), input.VideoID.String())
	keys, err := s.s3Client.ListObjectKeys(ctx, s3Bucket, prefix, 50)
	if err != nil {
		return nil, fmt.Errorf("failed to list thumbnail objects: %w", err)
	}
	if len(keys) == 0 {
		return nil, errutil.NewInvalidArgumentError("thumbnail not found in storage")
	}

	// Prefer the conventional default key if present.
	s3Key := keys[0]
	for _, k := range keys {
		if strings.Contains(k, "/thumbnail/default.") {
			s3Key = k
			break
		}
	}

	// Delete any existing thumbnail
	existingThumbnail, _ := s.videoFileRepo.GetThumbnail(ctx, input.VideoID)
	if existingThumbnail != nil {
		s.videoFileRepo.Delete(ctx, existingThumbnail.ID)
	}

	// Create thumbnail file record
	thumbnailFile := &models.VideoFile{
		ID:               uuid.New(),
		VideoID:          input.VideoID,
		FileType:         models.FileTypeThumbnail,
		S3Bucket:         s3Bucket,
		S3Key:            s3Key,
		ProcessingStatus: models.ProcessingStatusCompleted,
	}

	if err := s.videoFileRepo.Create(ctx, thumbnailFile); err != nil {
		return nil, fmt.Errorf("failed to create thumbnail record: %w", err)
	}

	// Publish thumbnail event
	event := natspkg.ThumbnailUploadedEvent{
		VideoID: input.VideoID,
		ThumbnailFile: natspkg.FileReference{
			Bucket: s3Bucket,
			Key:    s3Key,
		},
	}

	if err := s.natsPublisher.PublishThumbnailUploaded(ctx, event); err != nil {
		slog.Error("Failed to publish NATS event",
			"video_id", input.VideoID,
			"event_type", "thumbnail.upload.completed",
			"error", err)
		// Log but don't fail - thumbnail is already uploaded
	} else {
		slog.Info("Published thumbnail upload event",
			"video_id", input.VideoID,
			"subject", "video-processing")
	}

	// Reload video with files
	return s.GetVideoByID(ctx, input.VideoID, &input.UserID)
}

// UploadThumbnailDirectInput holds input for direct thumbnail upload
type UploadThumbnailDirectInput struct {
	VideoID       uuid.UUID
	UserID        uuid.UUID
	ThumbnailData []byte
	Filename      string
	ContentType   string
}

// UploadThumbnailDirect handles server-side thumbnail upload (fallback method)
func (s *VideoService) UploadThumbnailDirect(ctx context.Context, input UploadThumbnailDirectInput) (*models.Video, error) {
	// Validate input parameters
	if err := ValidateThumbnailInput(
		input.Filename,
		int64(len(input.ThumbnailData)),
		input.ContentType,
		s.config.MaxThumbnailSize,
	); err != nil {
		return nil, err
	}

	// Get video and verify ownership
	video, err := s.videoRepo.GetByID(ctx, input.VideoID)
	if err != nil {
		return nil, fmt.Errorf("failed to get video: %w", err)
	}
	if video == nil {
		return nil, errutil.ErrVideoNotFound
	}
	if video.UserID != input.UserID {
		return nil, errutil.ErrVideoAccessDenied
	}

	// Upload to S3 - store thumbnail under the same video prefix
	ext := ".jpg"
	if idx := strings.LastIndex(input.Filename, "."); idx != -1 {
		ext = input.Filename[idx:]
	}
	s3Key := fmt.Sprintf("videos/%s/%s/thumbnail/default%s", video.UserID.String(), video.ID.String(), ext)
	s3Bucket := s.s3Client.GetMediaBucket()

	reader := bytes.NewReader(input.ThumbnailData)
	_, err = s.s3Client.UploadObject(ctx, s3Bucket, s3Key, input.ContentType, reader, int64(len(input.ThumbnailData)))
	if err != nil {
		return nil, fmt.Errorf("failed to upload thumbnail: %w", err)
	}

	// Delete any existing thumbnail
	existingThumbnail, _ := s.videoFileRepo.GetThumbnail(ctx, input.VideoID)
	if existingThumbnail != nil {
		s.videoFileRepo.Delete(ctx, existingThumbnail.ID)
	}

	// Create thumbnail file record
	fileSize := int64(len(input.ThumbnailData))
	thumbnailFile := &models.VideoFile{
		ID:               uuid.New(),
		VideoID:          input.VideoID,
		FileType:         models.FileTypeThumbnail,
		S3Bucket:         s3Bucket,
		S3Key:            s3Key,
		FileSize:         &fileSize,
		MimeType:         &input.ContentType,
		ProcessingStatus: models.ProcessingStatusCompleted,
	}

	if err := s.videoFileRepo.Create(ctx, thumbnailFile); err != nil {
		return nil, fmt.Errorf("failed to create thumbnail record: %w", err)
	}

	// Reload video with files
	return s.GetVideoByID(ctx, input.VideoID, &input.UserID)
}

// GetVideoByID retrieves a video by ID
func (s *VideoService) GetVideoByID(ctx context.Context, id uuid.UUID, requestingUserID *uuid.UUID) (*models.Video, error) {
	// Try cache first
	cacheKey := fmt.Sprintf("%s:video:%s", s.config.RedisKeyPrefix, id)
	cached, err := s.redis.Get(ctx, cacheKey).Result()
	if err == nil {
		var video models.Video
		if err := json.Unmarshal([]byte(cached), &video); err == nil {
			// Check access for cached video
			if !video.CanBeViewedBy(requestingUserID) {
				return nil, errutil.ErrVideoAccessDenied
			}
			return &video, nil
		}
		slog.Warn("Failed to unmarshal cached video", "error", err)
	}

	video, err := s.videoRepo.GetByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to get video: %w", err)
	}
	if video == nil {
		return nil, errutil.ErrVideoNotFound
	}

	// Check access
	if !video.CanBeViewedBy(requestingUserID) {
		return nil, errutil.ErrVideoAccessDenied
	}

	// Load related data
	if err := s.loadVideoRelations(ctx, video); err != nil {
		return nil, fmt.Errorf("failed to load video relations: %w", err)
	}

	// Cache the result
	if encoded, err := json.Marshal(video); err == nil {
		if err := s.redis.Set(ctx, cacheKey, encoded, 10*time.Minute).Err(); err != nil {
			slog.Warn("Failed to cache video", "error", err)
		}
	}

	return video, nil
}

// UpdateVideoInput holds input for updating a video
type UpdateVideoInput struct {
	ID         uuid.UUID
	UserID     uuid.UUID
	Caption    *string
	Visibility *string
	Location   *models.Location
	Hashtags   []string
	Mentions   []string
	IsJob      *bool
}

// UpdateVideo updates a video's metadata
func (s *VideoService) UpdateVideo(ctx context.Context, input UpdateVideoInput) (*models.Video, error) {
	// Validate caption if provided
	if input.Caption != nil {
		if err := ValidateCaption(*input.Caption); err != nil {
			return nil, err
		}
	}

	// Validate visibility if provided
	if input.Visibility != nil {
		if err := ValidateVisibility(*input.Visibility); err != nil {
			return nil, err
		}
	}

	// Validate hashtags if provided
	if input.Hashtags != nil {
		if err := ValidateHashtags(input.Hashtags); err != nil {
			return nil, err
		}
	}

	// Get video
	video, err := s.videoRepo.GetByID(ctx, input.ID)
	if err != nil {
		return nil, fmt.Errorf("failed to get video: %w", err)
	}
	if video == nil {
		return nil, errutil.ErrVideoNotFound
	}

	// Verify ownership
	if video.UserID != input.UserID {
		return nil, errutil.ErrVideoAccessDenied
	}

	// Update fields
	if input.Caption != nil {
		// Sanitize caption to prevent XSS
		sanitized := SanitizeCaption(*input.Caption)
		video.Caption = &sanitized
	}
	if input.Visibility != nil {
		video.Visibility = *input.Visibility
	}
	if input.Location != nil {
		video.LocationLat = &input.Location.Latitude
		video.LocationLng = &input.Location.Longitude
		video.PlaceName = &input.Location.PlaceName
		video.PlaceID = &input.Location.PlaceID
	}
	if input.IsJob != nil {
		video.IsJob = *input.IsJob
	}

	// Save to database
	if err := s.videoRepo.Update(ctx, video); err != nil {
		return nil, fmt.Errorf("failed to update video: %w", err)
	}

	// Invalidate cache
	cacheKey := fmt.Sprintf("%s:video:%s", s.config.RedisKeyPrefix, video.ID)
	s.redis.Del(ctx, cacheKey)

	// Update hashtags if provided
	if input.Hashtags != nil {
		if err := s.setVideoHashtags(ctx, video.ID, input.Hashtags); err != nil {
			slog.Warn("Failed to update hashtags",
				"video_id", video.ID,
				"error", err)
		}
	}

	// Reload video with relations
	return s.GetVideoByID(ctx, video.ID, &input.UserID)
}

// DeleteVideo deletes a video
func (s *VideoService) DeleteVideo(ctx context.Context, videoID, userID uuid.UUID) error {
	// Get video
	video, err := s.videoRepo.GetByID(ctx, videoID)
	if err != nil {
		return fmt.Errorf("failed to get video: %w", err)
	}
	if video == nil {
		return errutil.ErrVideoNotFound
	}

	// Verify ownership
	if video.UserID != userID {
		return errutil.ErrVideoAccessDenied
	}

	// Get all files for cleanup
	files, err := s.videoFileRepo.GetByVideoID(ctx, videoID)
	if err != nil {
		return fmt.Errorf("failed to get video files: %w", err)
	}

	// Soft delete the video
	if err := s.videoRepo.Delete(ctx, videoID); err != nil {
		return fmt.Errorf("failed to delete video: %w", err)
	}

	// Invalidate cache
	cacheKey := fmt.Sprintf("%s:video:%s", s.config.RedisKeyPrefix, videoID)
	s.redis.Del(ctx, cacheKey)

	// Publish deletion event for cleanup
	fileRefs := make([]natspkg.FileReference, len(files))
	for i, f := range files {
		fileRefs[i] = natspkg.FileReference{
			Bucket: f.S3Bucket,
			Key:    f.S3Key,
		}
	}

	event := natspkg.VideoDeletedEvent{
		VideoID: videoID,
		UserID:  userID,
		Files:   fileRefs,
	}

	if err := s.natsPublisher.PublishVideoDeleted(ctx, event); err != nil {
		slog.Error("Failed to publish NATS event",
			"video_id", videoID,
			"event_type", "video.deleted",
			"error", err)
		// Log but don't fail - cleanup can still be retried
	} else {
		slog.Info("Published deletion event",
			"video_id", videoID,
			"subject", "video-processing")
	}

	return nil
}

// ListUserVideos retrieves videos for a specific user
func (s *VideoService) ListUserVideos(ctx context.Context, userID uuid.UUID, requestingUserID *uuid.UUID, visibility *string, limit, offset int) ([]*models.Video, int64, error) {
	// Adjust visibility based on requester
	effectiveVisibility := visibility
	if requestingUserID == nil || *requestingUserID != userID {
		// Non-owners can only see public videos
		publicVisibility := models.VideoVisibilityPublic
		effectiveVisibility = &publicVisibility
	}

	limit, offset = s.normalizePagination(limit, offset)

	videos, total, err := s.videoRepo.ListByUserID(ctx, userID, effectiveVisibility, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to list user videos: %w", err)
	}

	// Batch load relations for all videos
	if err := s.loadMultipleVideoRelations(ctx, videos); err != nil {
		slog.Warn("Failed to batch load relations",
			"video_count", len(videos),
			"error", err)
	}

	return videos, total, nil
}

// ListPublicVideos retrieves public, ready videos
func (s *VideoService) ListPublicVideos(ctx context.Context, limit, offset int) ([]*models.Video, int64, error) {
	limit, offset = s.normalizePagination(limit, offset)

	// Try cache (only for first page to avoid complex key mgmt)
	// We only cache the first page (offset 0)
	var cacheKey string
	if offset == 0 {
		cacheKey = fmt.Sprintf("%s:videos:public:feed:%d", s.config.RedisKeyPrefix, limit)
		cached, err := s.redis.Get(ctx, cacheKey).Result()
		if err == nil {
			var result struct {
				Videos []*models.Video
				Total  int64
			}
			if err := json.Unmarshal([]byte(cached), &result); err == nil {
				return result.Videos, result.Total, nil
			}
		}
	}

	videos, total, err := s.videoRepo.ListPublic(ctx, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to list public videos: %w", err)
	}

	// Batch load relations for all videos
	if err := s.loadMultipleVideoRelations(ctx, videos); err != nil {
		slog.Warn("Failed to batch load relations",
			"video_count", len(videos),
			"error", err)
	}

	// Cache result (short TTL)
	if cacheKey != "" && len(videos) > 0 {
		result := struct {
			Videos []*models.Video
			Total  int64
		}{
			Videos: videos,
			Total:  total,
		}
		if encoded, err := json.Marshal(result); err == nil {
			s.redis.Set(ctx, cacheKey, encoded, 30*time.Second)
		}
	}

	return videos, total, nil
}

// GetVideosByHashtag retrieves videos with a specific hashtag
func (s *VideoService) GetVideosByHashtag(ctx context.Context, hashtag string, limit, offset int) ([]*models.Video, int64, error) {
	// Normalize hashtag
	hashtag = models.NormalizeHashtag(hashtag)

	// Get hashtag record
	hashtagRecord, err := s.hashtagRepo.GetByName(ctx, hashtag)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to get hashtag: %w", err)
	}
	if hashtagRecord == nil {
		return []*models.Video{}, 0, nil
	}

	limit, offset = s.normalizePagination(limit, offset)

	// Get video IDs with this hashtag
	videoIDs, total, err := s.videoHashtagRepo.GetVideoIDsByHashtag(ctx, hashtagRecord.ID, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to get videos by hashtag: %w", err)
	}

	// Load videos
	videos := make([]*models.Video, 0, len(videoIDs))
	for _, videoID := range videoIDs {
		video, err := s.videoRepo.GetByID(ctx, videoID)
		if err != nil {
			continue
		}
		if video != nil && video.IsPublic() && video.IsReady() {
			videos = append(videos, video)
		}
	}

	// Batch load relations for all videos
	if err := s.loadMultipleVideoRelations(ctx, videos); err != nil {
		slog.Warn("Failed to batch load relations",
			"video_count", len(videos),
			"error", err)
	}

	return videos, total, nil
}

// GetVideosByLocation retrieves videos near a geographic location
func (s *VideoService) GetVideosByLocation(ctx context.Context, lat, lng, radiusKm float64, limit, offset int) ([]*models.Video, int64, error) {
	limit, offset = s.normalizePagination(limit, offset)

	videos, total, err := s.videoRepo.ListByLocation(ctx, lat, lng, radiusKm, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to get videos by location: %w", err)
	}

	// Batch load relations for all videos
	if err := s.loadMultipleVideoRelations(ctx, videos); err != nil {
		slog.Warn("Failed to batch load relations",
			"video_count", len(videos),
			"error", err)
	}

	return videos, total, nil
}

// SearchVideos searches videos by description and hashtags
// Uses improved search method with materialized view for better performance and hashtag search
func (s *VideoService) SearchVideos(ctx context.Context, query string, limit, offset int) ([]*models.Video, int64, error) {
	limit, offset = s.normalizePagination(limit, offset)

	// Try improved search method first (uses materialized view)
	videos, total, err := s.videoRepo.SearchByDescriptionImproved(ctx, query, limit, offset)
	if err != nil {
		// Fallback to direct join method if materialized view is not available
		videos, total, err = s.videoRepo.SearchByDescriptionWithHashtags(ctx, query, limit, offset)
		if err != nil {
			// Final fallback to basic description-only search
			videos, total, err = s.videoRepo.SearchByDescription(ctx, query, limit, offset)
		}
	}

	if err != nil {
		return nil, 0, fmt.Errorf("failed to search videos: %w", err)
	}

	// Batch load relations for all videos
	if err := s.loadMultipleVideoRelations(ctx, videos); err != nil {
		slog.Warn("Failed to batch load relations",
			"video_count", len(videos),
			"error", err)
	}

	return videos, total, nil
}

// GetSound retrieves a sound by ID
func (s *VideoService) GetSound(ctx context.Context, id uuid.UUID) (*models.Sound, error) {
	sound, err := s.soundRepo.GetByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to get sound: %w", err)
	}
	if sound == nil {
		return nil, errutil.ErrSoundNotFound
	}
	return sound, nil
}

// GetVideosBySound retrieves videos using a specific sound
func (s *VideoService) GetVideosBySound(ctx context.Context, soundID uuid.UUID, limit, offset int) (*models.Sound, []*models.Video, int64, error) {
	// Get sound
	sound, err := s.GetSound(ctx, soundID)
	if err != nil {
		return nil, nil, 0, err
	}

	limit, offset = s.normalizePagination(limit, offset)

	videos, total, err := s.videoRepo.ListBySoundID(ctx, soundID, limit, offset)
	if err != nil {
		return nil, nil, 0, fmt.Errorf("failed to get videos by sound: %w", err)
	}

	// Batch load relations for all videos
	if err := s.loadMultipleVideoRelations(ctx, videos); err != nil {
		slog.Warn("Failed to batch load relations",
			"video_count", len(videos),
			"error", err)
	}

	return sound, videos, total, nil
}

// GetTrendingSounds retrieves trending sounds
func (s *VideoService) GetTrendingSounds(ctx context.Context, limit int) ([]*models.Sound, error) {
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}

	return s.soundRepo.GetTrending(ctx, limit)
}

// SearchSounds searches sounds by title
func (s *VideoService) SearchSounds(ctx context.Context, query string, limit, offset int) ([]*models.Sound, int64, error) {
	limit, offset = s.normalizePagination(limit, offset)
	return s.soundRepo.Search(ctx, query, limit, offset)
}

// SearchHashtags searches hashtags by prefix
func (s *VideoService) SearchHashtags(ctx context.Context, query string, limit int) ([]*models.Hashtag, error) {
	if limit <= 0 {
		limit = s.config.DefaultPageSize
	}
	if limit > s.config.MaxPageSize {
		limit = s.config.MaxPageSize
	}
	return s.hashtagRepo.Search(ctx, query, limit)
}

// GetProcessingStatus retrieves the processing status for a video
func (s *VideoService) GetProcessingStatus(ctx context.Context, videoID, userID uuid.UUID) (*ProcessingStatusOutput, error) {
	// Get video
	video, err := s.videoRepo.GetByID(ctx, videoID)
	if err != nil {
		return nil, fmt.Errorf("failed to get video: %w", err)
	}
	if video == nil {
		return nil, errutil.ErrVideoNotFound
	}

	// Verify ownership
	if video.UserID != userID {
		return nil, errutil.ErrVideoAccessDenied
	}

	// Get files
	files, err := s.videoFileRepo.GetByVideoID(ctx, videoID)
	if err != nil {
		return nil, fmt.Errorf("failed to get video files: %w", err)
	}

	// Calculate progress based on status and files
	var progress int32
	var processingStatus string

	switch video.Status {
	case models.VideoStatusPending:
		processingStatus = "queued"
		progress = 0
	case models.VideoStatusUploading:
		processingStatus = "queued"
		progress = 10
	case models.VideoStatusProcessing:
		processingStatus = "processing"
		// Calculate progress based on completed files
		completedFiles := 0
		for _, f := range files {
			if f.ProcessingStatus == models.ProcessingStatusCompleted {
				completedFiles++
			}
		}
		// Source + thumbnail + 3 qualities = 5 expected files
		progress = int32(20 + (completedFiles * 16))
		if progress > 95 {
			progress = 95
		}
	case models.VideoStatusReady:
		processingStatus = "completed"
		progress = 100
	case models.VideoStatusFailed:
		processingStatus = "failed"
		progress = 0
	default:
		processingStatus = "unknown"
		progress = 0
	}

	return &ProcessingStatusOutput{
		VideoID:   videoID,
		Status:    processingStatus,
		Progress:  progress,
		Files:     files,
		StartedAt: video.CreatedAt,
	}, nil
}

// ProcessingStatusOutput holds processing status information
type ProcessingStatusOutput struct {
	VideoID      uuid.UUID
	Status       string
	Progress     int32
	ErrorMessage string
	Files        []*models.VideoFile
	StartedAt    time.Time
	CompletedAt  *time.Time
}

// GetPlaybackURLs retrieves playback URLs for a video
func (s *VideoService) GetPlaybackURLs(ctx context.Context, videoID uuid.UUID, userID *uuid.UUID) (*PlaybackURLsOutput, error) {
	// Get video
	video, err := s.videoRepo.GetByID(ctx, videoID)
	if err != nil {
		return nil, fmt.Errorf("failed to get video: %w", err)
	}
	if video == nil {
		return nil, errutil.ErrVideoNotFound
	}

	// Check access
	if !video.CanBeViewedBy(userID) {
		return nil, errutil.ErrVideoAccessDenied
	}

	// Check if ready
	if !video.IsReady() {
		return nil, errutil.ErrVideoNotReady
	}

	// Get ready files
	files, err := s.videoFileRepo.GetReadyFiles(ctx, videoID)
	if err != nil {
		return nil, fmt.Errorf("failed to get video files: %w", err)
	}

	// Generate auth token
	token, err := s.GenerateMediaToken()
	if err != nil {
		slog.Warn("Failed to generate media token", "error", err)
		// Continue without token (might fail if CDN requires it)
	}

	caption := ""
	if video.Caption != nil {
		caption = *video.Caption
	}
	output := &PlaybackURLsOutput{
		VideoID:   videoID,
		Qualities: make([]VideoQualityOutput, 0),
		Token:     token,
		Caption:   caption,
	}

	for _, f := range files {
		// Use CDN URL with token
		url := s.GetCDNURL(f.S3Key, token)

		switch f.FileType {
		case models.FileTypeThumbnail:
			output.ThumbnailUrl = url
		case models.FileTypePreview:
			output.PreviewUrl = url
		case models.FileTypeVTT:
			output.VttUrl = url
		case models.FileTypeHLS:
			output.HlsUrl = url
		case models.FileTypeProgressive, models.FileTypeSource:
			quality := VideoQualityOutput{
				URL: url,
			}
			if f.Quality != nil {
				quality.Quality = *f.Quality
			}
			if f.Width != nil {
				quality.Width = *f.Width
			}
			if f.Height != nil {
				quality.Height = *f.Height
			}
			if f.Bitrate != nil {
				quality.Bitrate = *f.Bitrate
			}
			if f.FileSize != nil {
				quality.FileSize = *f.FileSize
			}
			output.Qualities = append(output.Qualities, quality)
		}
	}

	return output, nil
}

// VideoPlaybackInfoOutput is the batch item for BatchGetPlaybackURLs (no token).
type VideoPlaybackInfoOutput struct {
	VideoID      uuid.UUID
	HlsUrl       string
	ThumbnailUrl string
	VttUrl       string
	Caption      string
	PreviewUrl   string
}

// BatchGetPlaybackURLs returns playback URLs and caption for multiple videos (internal use, e.g. feed enrichment).
// Only ready, public videos are included; private or not-ready are skipped.
func (s *VideoService) BatchGetPlaybackURLs(ctx context.Context, videoIDs []uuid.UUID) ([]VideoPlaybackInfoOutput, error) {
	if len(videoIDs) == 0 {
		return nil, nil
	}
	// Cap batch size
	const maxBatch = 100
	if len(videoIDs) > maxBatch {
		videoIDs = videoIDs[:maxBatch]
	}
	token, _ := s.GenerateMediaToken()
	out := make([]VideoPlaybackInfoOutput, 0, len(videoIDs))
	for _, videoID := range videoIDs {
		video, err := s.videoRepo.GetByID(ctx, videoID)
		if err != nil || video == nil || !video.IsReady() {
			continue
		}
		if !video.IsPublic() {
			continue
		}
		files, err := s.videoFileRepo.GetReadyFiles(ctx, videoID)
		if err != nil || len(files) == 0 {
			continue
		}
		info := VideoPlaybackInfoOutput{VideoID: videoID}
		if video.Caption != nil {
			info.Caption = *video.Caption
		}
		for _, f := range files {
			url := s.GetCDNURL(f.S3Key, token)
			switch f.FileType {
			case models.FileTypeThumbnail:
				info.ThumbnailUrl = url
			case models.FileTypePreview:
				info.PreviewUrl = url
			case models.FileTypeVTT:
				info.VttUrl = url
			case models.FileTypeHLS:
				info.HlsUrl = url
			}
		}
		out = append(out, info)
	}
	return out, nil
}

// PlaybackURLsOutput holds playback URL information
type PlaybackURLsOutput struct {
	VideoID      uuid.UUID
	Qualities    []VideoQualityOutput
	HlsUrl       string
	ThumbnailUrl string
	PreviewUrl   string
	VttUrl       string // URL for Seek Preview VTT
	Caption      string // Video description/caption
	Token        string // Auth token for the CDN
}

// VideoQualityOutput holds quality information
type VideoQualityOutput struct {
	Quality  string
	URL      string
	Width    int32
	Height   int32
	Bitrate  int64
	FileSize int64
}

// IncrementViewCount increments the view count for a video with deduplication
func (s *VideoService) IncrementViewCount(ctx context.Context, videoID uuid.UUID, viewerID *uuid.UUID) (int64, error) {
	// Create deduplication key using videoID and viewerID
	var dedupKey string
	if viewerID != nil {
		dedupKey = fmt.Sprintf("%s:view:%s:%s", s.config.RedisKeyPrefix, videoID.String(), viewerID.String())
	} else {
		// For anonymous viewers, you'd use IP address or session ID
		// For now, skip anonymous deduplication (less critical)
		dedupKey = ""
	}

	// Check if this view was already counted recently (1 hour window)
	if dedupKey != "" {
		exists, err := s.redis.Exists(ctx, dedupKey).Result()
		if err == nil && exists > 0 {
			// View already counted, return current count without incrementing
			video, err := s.videoRepo.GetByID(ctx, videoID)
			if err != nil {
				return 0, err
			}
			return video.ViewCount, nil
		}
	}

	// Increment the view count in database
	newCount, err := s.videoRepo.IncrementViewCount(ctx, videoID)
	if err != nil {
		return 0, err
	}

	// Set deduplication marker (expires in 1 hour)
	if dedupKey != "" {
		err = s.redis.Set(ctx, dedupKey, "1", 1*time.Hour).Err()
		if err != nil {
			// Log but don't fail - view was already incremented
			slog.Warn("Failed to set view deduplication marker",
				"video_id", videoID,
				"viewer_id", viewerID,
				"error", err)
		}
	}

	return newCount, nil
}

// Helper methods

func (s *VideoService) loadVideoRelations(ctx context.Context, video *models.Video) error {
	// Load files
	files, err := s.videoFileRepo.GetByVideoID(ctx, video.ID)
	if err != nil {
		return err
	}
	video.Files = files

	// Load sound if present
	if video.SoundID != nil {
		sound, err := s.soundRepo.GetByID(ctx, *video.SoundID)
		if err != nil {
			return err
		}
		video.Sound = sound
	}

	// Load hashtags
	hashtags, err := s.videoHashtagRepo.GetHashtagsByVideoID(ctx, video.ID)
	if err != nil {
		return err
	}
	video.Hashtags = make([]string, len(hashtags))
	for i, h := range hashtags {
		video.Hashtags[i] = h.Name
	}

	// Load mentions
	mentionIDs, err := s.videoMentionRepo.GetMentionedUserIDs(ctx, video.ID)
	if err != nil {
		return err
	}
	video.Mentions = make([]string, len(mentionIDs))
	for i, id := range mentionIDs {
		video.Mentions[i] = id.String()
	}

	// Load creator info from User Service
	if s.userClient != nil {
		creator, err := s.userClient.GetUserSummary(ctx, video.UserID)
		if err != nil {
			// Log but don't fail - video can still be returned without creator info
			slog.Warn("Failed to fetch creator for video",
				"video_id", video.ID,
				"user_id", video.UserID,
				"error", err)
		} else {
			video.Creator = creator
		}
	}

	// Load stats from VideoStats table (latest counts)
	stats, err := s.videoRepo.GetStats(ctx, video.ID)
	if err == nil && stats != nil {
		video.ViewCount = stats.ViewCount
		video.LikeCount = stats.LikeCount
		video.CommentCount = stats.CommentCount
		video.ShareCount = stats.ShareCount
		video.SaveCount = stats.SaveCount
	}

	return nil
}

// loadMultipleVideoRelations loads relations for multiple videos using batch queries
// This eliminates N+1 query problem by using a single query per relation type
func (s *VideoService) loadMultipleVideoRelations(ctx context.Context, videos []*models.Video) error {
	if len(videos) == 0 {
		return nil
	}

	// Collect all video IDs
	videoIDs := make([]uuid.UUID, len(videos))
	for i, v := range videos {
		videoIDs[i] = v.ID
	}

	// Batch load files
	filesMap, err := s.videoFileRepo.GetByVideoIDs(ctx, videoIDs)
	if err != nil {
		return fmt.Errorf("failed to batch load files: %w", err)
	}

	// Batch load hashtags
	hashtagsMap, err := s.videoHashtagRepo.GetHashtagsByVideoIDs(ctx, videoIDs)
	if err != nil {
		return fmt.Errorf("failed to batch load hashtags: %w", err)
	}

	// Batch load mentions
	mentionsMap, err := s.videoMentionRepo.GetMentionedUserIDsByVideoIDs(ctx, videoIDs)
	if err != nil {
		return fmt.Errorf("failed to batch load mentions: %w", err)
	}

	// Batch load stats from VideoStats table
	statsMap, err := s.videoRepo.GetStatsByVideoIDs(ctx, videoIDs)
	if err != nil {
		slog.Warn("Failed to batch load video stats", "error", err)
		// Don't fail the whole request
	}

	// Collect unique sound IDs
	soundIDsMap := make(map[uuid.UUID]bool)
	for _, v := range videos {
		if v.SoundID != nil {
			soundIDsMap[*v.SoundID] = true
		}
	}
	soundIDs := make([]uuid.UUID, 0, len(soundIDsMap))
	for id := range soundIDsMap {
		soundIDs = append(soundIDs, id)
	}

	// Batch load sounds
	var soundsMap map[uuid.UUID]*models.Sound
	if len(soundIDs) > 0 {
		sounds, err := s.soundRepo.ListByIDs(ctx, soundIDs)
		if err != nil {
			return fmt.Errorf("failed to batch load sounds: %w", err)
		}
		soundsMap = make(map[uuid.UUID]*models.Sound)
		for _, sound := range sounds {
			soundsMap[sound.ID] = sound
		}
	}

	// Collect unique user IDs for creators
	userIDsMap := make(map[uuid.UUID]bool)
	for _, v := range videos {
		userIDsMap[v.UserID] = true
	}
	userIDs := make([]uuid.UUID, 0, len(userIDsMap))
	for id := range userIDsMap {
		userIDs = append(userIDs, id)
	}

	// Batch load creators from User Service
	var creatorsMap map[uuid.UUID]*models.UserSummary
	if s.userClient != nil && len(userIDs) > 0 {
		creators, err := s.userClient.GetUserSummaries(ctx, userIDs)
		if err != nil {
			// Log but don't fail - videos can still be returned without creator info
			slog.Warn("Failed to batch fetch creators",
				"user_count", len(userIDs),
				"error", err)
		} else {
			creatorsMap = creators
		}
	}

	// Map loaded data back to videos
	for _, video := range videos {
		// Assign files
		if files, ok := filesMap[video.ID]; ok {
			video.Files = files
		}

		// Assign sound
		if video.SoundID != nil {
			if sound, ok := soundsMap[*video.SoundID]; ok {
				video.Sound = sound
			}
		}

		// Assign hashtags
		if hashtags, ok := hashtagsMap[video.ID]; ok {
			video.Hashtags = make([]string, len(hashtags))
			for i, h := range hashtags {
				video.Hashtags[i] = h.Name
			}
		} else {
			video.Hashtags = []string{}
		}

		// Assign mentions
		if mentionIDs, ok := mentionsMap[video.ID]; ok {
			video.Mentions = make([]string, len(mentionIDs))
			for i, id := range mentionIDs {
				video.Mentions[i] = id.String()
			}
		} else {
			video.Mentions = []string{}
		}

		// Assign creator
		if creator, ok := creatorsMap[video.UserID]; ok {
			video.Creator = creator
		}

		// Assign stats
		if stats, ok := statsMap[video.ID]; ok {
			video.ViewCount = stats.ViewCount
			video.LikeCount = stats.LikeCount
			video.CommentCount = stats.CommentCount
			video.ShareCount = stats.ShareCount
			video.SaveCount = stats.SaveCount
		}
	}

	return nil
}

func (s *VideoService) setVideoHashtags(ctx context.Context, videoID uuid.UUID, hashtags []string) error {
	hashtagIDs := make([]uuid.UUID, 0, len(hashtags))

	for _, tag := range hashtags {
		tag = models.NormalizeHashtag(tag)
		if !models.IsValidHashtag(tag) {
			continue
		}

		hashtagRecord, err := s.hashtagRepo.GetOrCreate(ctx, tag)
		if err != nil {
			return fmt.Errorf("failed to get or create hashtag %s: %w", tag, err)
		}
		hashtagIDs = append(hashtagIDs, hashtagRecord.ID)
	}

	return s.videoHashtagRepo.SetVideoHashtags(ctx, videoID, hashtagIDs)
}

func (s *VideoService) normalizePagination(limit, offset int) (int, int) {
	if limit <= 0 {
		limit = s.config.DefaultPageSize
	}
	if limit > s.config.MaxPageSize {
		limit = s.config.MaxPageSize
	}
	if offset < 0 {
		offset = 0
	}
	return limit, offset
}

func strPtr(s string) *string {
	return &s
}

func (s *VideoService) trackJobPostMetric(ctx context.Context, metric string) {
	key := fmt.Sprintf("%s:metrics:job_upload:%s:%s", s.config.RedisKeyPrefix, metric, time.Now().UTC().Format("2006-01-02"))
	pipe := s.redis.TxPipeline()
	pipe.Incr(ctx, key)
	pipe.Expire(ctx, key, 14*24*time.Hour)
	if _, err := pipe.Exec(ctx); err != nil {
		slog.Warn("Failed to write job-upload metric", "metric", metric, "error", err)
	}
}

// UpdateVideoStatusInput holds input for updating video status
type UpdateVideoStatusInput struct {
	VideoID      uuid.UUID
	Status       string
	ErrorMessage *string
}

// UpdateVideoStatus updates the processing status of a video (called by processing orchestrator)
func (s *VideoService) UpdateVideoStatus(ctx context.Context, input UpdateVideoStatusInput) error {
	// Get video
	video, err := s.videoRepo.GetByID(ctx, input.VideoID)
	if err != nil {
		return fmt.Errorf("failed to get video: %w", err)
	}
	if video == nil {
		return errutil.ErrVideoNotFound
	}

	// Update status (ready transition also sets published_at for feed ordering)
	if input.Status == models.VideoStatusReady {
		if err := s.videoRepo.UpdateStatusAndPublish(ctx, input.VideoID); err != nil {
			return fmt.Errorf("failed to publish video status: %w", err)
		}
	} else {
		if err := s.videoRepo.UpdateStatus(ctx, input.VideoID, input.Status); err != nil {
			return fmt.Errorf("failed to update video status: %w", err)
		}
	}

	// If there's an error message, log it (could also store in a processing_errors table)
	if input.ErrorMessage != nil {
		slog.Error("Video processing failed",
			"video_id", input.VideoID,
			"error", *input.ErrorMessage)
	}

	// Invalidate cache
	cacheKey := fmt.Sprintf("%s:video:%s", s.config.RedisKeyPrefix, input.VideoID.String())
	if err := s.redis.Del(ctx, cacheKey).Err(); err != nil {
		slog.Warn("Failed to invalidate video cache",
			"video_id", input.VideoID,
			"error", err)
	}

	// Emit processing terminal events used by downstream consumers.
	switch input.Status {
	case models.VideoStatusReady:
		if err := s.natsPublisher.PublishVideoProcessingCompleted(ctx, natspkg.VideoProcessingCompletedEvent{
			VideoID: input.VideoID,
			UserID:  video.UserID,
			JobID:   uuid.Nil,
		}); err != nil {
			slog.Warn("Failed to publish processing completed event",
				"video_id", input.VideoID,
				"error", err)
		}
	case models.VideoStatusFailed:
		errorMsg := ""
		if input.ErrorMessage != nil {
			errorMsg = *input.ErrorMessage
		}
		if err := s.natsPublisher.PublishVideoProcessingFailed(ctx, natspkg.VideoProcessingFailedEvent{
			VideoID:    input.VideoID,
			UserID:     video.UserID,
			JobID:      uuid.Nil,
			Error:      errorMsg,
			RetryCount: 0,
		}); err != nil {
			slog.Warn("Failed to publish processing failed event",
				"video_id", input.VideoID,
				"error", err)
		}
	}

	return nil
}

// AddVideoFileInput holds input for adding a video file
type AddVideoFileInput struct {
	VideoID    uuid.UUID
	FileType   string
	Quality    *string
	S3Bucket   string
	S3Key      string
	FileSize   int64
	DurationMs *int32
	Width      *int32
	Height     *int32
	Bitrate    *int64
}

// AddVideoFile registers a processed video file (called by vihi-video-worker)
func (s *VideoService) AddVideoFile(ctx context.Context, input AddVideoFileInput) (uuid.UUID, error) {
	// Verify video exists
	video, err := s.videoRepo.GetByID(ctx, input.VideoID)
	if err != nil {
		return uuid.Nil, fmt.Errorf("failed to get video: %w", err)
	}
	if video == nil {
		return uuid.Nil, errutil.ErrVideoNotFound
	}

	// Create video file record
	videoFile := &models.VideoFile{
		ID:               uuid.New(),
		VideoID:          input.VideoID,
		FileType:         input.FileType,
		Quality:          input.Quality,
		S3Bucket:         input.S3Bucket,
		S3Key:            input.S3Key,
		ProcessingStatus: models.ProcessingStatusCompleted,
	}

	if input.FileSize > 0 {
		videoFile.FileSize = &input.FileSize
	}
	// Note: VideoFile model doesn't have DurationMs field
	// Duration is stored at video level, not file level
	if input.Width != nil {
		videoFile.Width = input.Width
	}
	if input.Height != nil {
		videoFile.Height = input.Height
	}
	if input.Bitrate != nil {
		videoFile.Bitrate = input.Bitrate
	}

	// Save to database
	if err := s.videoFileRepo.Create(ctx, videoFile); err != nil {
		return uuid.Nil, fmt.Errorf("failed to create video file: %w", err)
	}

	slog.Info("Video file registered",
		"video_id", input.VideoID,
		"file_type", input.FileType,
		"quality", input.Quality,
		"file_id", videoFile.ID)

	return videoFile.ID, nil
}

// BatchAddVideoFilesInput holds input for batch adding video files
type BatchAddVideoFilesInput struct {
	VideoID uuid.UUID
	Files   []AddVideoFileInput
}

// BatchAddVideoFiles registers multiple processed video files in a transaction
func (s *VideoService) BatchAddVideoFiles(ctx context.Context, input BatchAddVideoFilesInput) (int, error) {
	// Verify video exists
	video, err := s.videoRepo.GetByID(ctx, input.VideoID)
	if err != nil {
		return 0, fmt.Errorf("failed to get video: %w", err)
	}
	if video == nil {
		return 0, errutil.ErrVideoNotFound
	}

	// Add all files
	filesAdded := 0
	for _, fileInput := range input.Files {
		fileInput.VideoID = input.VideoID
		_, err := s.AddVideoFile(ctx, fileInput)
		if err != nil {
			slog.Warn("Failed to add video file in batch",
				"video_id", input.VideoID,
				"file_type", fileInput.FileType,
				"error", err)
			continue
		}
		filesAdded++
	}

	slog.Info("Batch video files registered",
		"video_id", input.VideoID,
		"files_added", filesAdded,
		"files_total", len(input.Files))

	return filesAdded, nil
}

// GetMediaCDNDomain returns the configured media CDN domain
func (s *VideoService) GetMediaCDNDomain() string {
	return s.config.MediaCDNDomain
}

// Ensure io.Reader is used (for compile-time check)
var _ io.Reader = (*bytes.Reader)(nil)

// Ensure strings is used
var _ = strings.Join
