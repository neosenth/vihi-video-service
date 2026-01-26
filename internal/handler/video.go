package handler

import (
	"context"
	"encoding/json"
	"fmt"

	"connectrpc.com/connect"
	"github.com/google/uuid"

	"vihi-video-service/internal/models"
	"vihi-video-service/internal/service"
	"vihi-video-service/pkg/errutil"

	commonv1 "git.xsenth.com/neosenth/vihi-gen-go/common/v1"
	videov1 "git.xsenth.com/neosenth/vihi-gen-go/video/v1"
	"git.xsenth.com/neosenth/vihi-gen-go/video/v1/videov1connect"
)

// VideoServiceHandler implements the VideoService RPC handlers
type VideoServiceHandler struct {
	videoService *service.VideoService
	cdnDomain    string
}

// NewVideoServiceHandler creates a new video service handler
func NewVideoServiceHandler(videoService *service.VideoService) *VideoServiceHandler {
	return &VideoServiceHandler{
		videoService: videoService,
		cdnDomain:    videoService.GetMediaCDNDomain(),
	}
}

// Ensure we implement the interface
var _ videov1connect.VideoServiceHandler = (*VideoServiceHandler)(nil)

// getUserIDFromContext extracts the user ID from the request context
// This should be set by the auth middleware
func getUserIDFromContext(ctx context.Context) (uuid.UUID, error) {
	// The auth middleware should set this header
	userIDStr := ""
	if md, ok := ctx.Value("user_id").(string); ok {
		userIDStr = md
	}

	if userIDStr == "" {
		return uuid.Nil, errutil.ErrUnauthorized
	}

	userID, err := uuid.Parse(userIDStr)
	if err != nil {
		return uuid.Nil, errutil.ErrUnauthorized
	}

	return userID, nil
}

// optionalUserIDFromContext extracts the user ID if present, but doesn't require it
func optionalUserIDFromContext(ctx context.Context) *uuid.UUID {
	userID, err := getUserIDFromContext(ctx)
	if err != nil {
		return nil
	}
	return &userID
}

// InitiateVideoUpload initiates a video upload and returns presigned URLs
func (h *VideoServiceHandler) InitiateVideoUpload(
	ctx context.Context,
	req *connect.Request[videov1.InitiateVideoUploadRequest],
) (*connect.Response[videov1.InitiateVideoUploadResponse], error) {
	userID, err := getUserIDFromContext(ctx)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	// Build input
	input := service.InitiateVideoUploadInput{
		UserID:      userID,
		Filename:    req.Msg.GetFilename(),
		FileSize:    req.Msg.GetFileSize(),
		ContentType: req.Msg.GetContentType(),
		Hashtags:    req.Msg.GetHashtags(),
		Mentions:    req.Msg.GetMentions(),
	}

	if req.Msg.Description != nil {
		input.Description = req.Msg.Description
	}
	if req.Msg.Visibility != nil {
		input.Visibility = visibilityToString(*req.Msg.Visibility)
	}
	if req.Msg.GetLocation() != nil {
		input.Location = &models.Location{
			Latitude:  req.Msg.GetLocation().GetLatitude(),
			Longitude: req.Msg.GetLocation().GetLongitude(),
			PlaceName: req.Msg.GetLocation().GetPlaceName(),
			PlaceID:   req.Msg.GetLocation().GetPlaceId(),
		}
	}
	if req.Msg.SoundId != nil {
		soundID, err := uuid.Parse(*req.Msg.SoundId)
		if err == nil {
			input.SoundID = &soundID
		}
	}
	if req.Msg.SoundStartMs != nil {
		input.SoundStartMs = req.Msg.SoundStartMs
	}

	output, err := h.videoService.InitiateVideoUpload(ctx, input)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	// Build response
	resp := &videov1.InitiateVideoUploadResponse{
		VideoId:     output.VideoID.String(),
		UploadUrl:   output.UploadURL,
		UploadId:    output.UploadID,
		Headers:     output.Headers,
		ExpiresAt:   output.ExpiresAt.Unix(),
		IsMultipart: output.IsMultipart,
	}

	if output.IsMultipart {
		resp.Parts = make([]*videov1.UploadPart, len(output.Parts))
		for i, p := range output.Parts {
			resp.Parts[i] = &videov1.UploadPart{
				PartNumber: p.PartNumber,
				UploadUrl:  p.UploadURL,
				StartByte:  p.StartByte,
				EndByte:    p.EndByte,
			}
		}
	}

	return connect.NewResponse(resp), nil
}

// ConfirmVideoUpload confirms that a video was uploaded
func (h *VideoServiceHandler) ConfirmVideoUpload(
	ctx context.Context,
	req *connect.Request[videov1.ConfirmVideoUploadRequest],
) (*connect.Response[videov1.ConfirmVideoUploadResponse], error) {
	userID, err := getUserIDFromContext(ctx)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	videoID, err := uuid.Parse(req.Msg.GetVideoId())
	if err != nil {
		return nil, errutil.NewInvalidArgumentError("invalid video_id")
	}

	// Build parts
	parts := make([]service.CompletedPart, len(req.Msg.GetParts()))
	for i, p := range req.Msg.GetParts() {
		parts[i] = service.CompletedPart{
			PartNumber: p.GetPartNumber(),
			ETag:       p.GetEtag(),
		}
	}

	input := service.ConfirmVideoUploadInput{
		VideoID: videoID,
		UserID:  userID,
		ETag:    req.Msg.GetEtag(),
		Parts:   parts,
	}

	output, err := h.videoService.ConfirmVideoUpload(ctx, input)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	resp := &videov1.ConfirmVideoUploadResponse{
		Video:           videoToProto(output.Video, h.cdnDomain),
		ProcessingJobId: output.ProcessingJobID,
	}

	return connect.NewResponse(resp), nil
}

// CancelUpload cancels an in-progress upload
func (h *VideoServiceHandler) CancelUpload(
	ctx context.Context,
	req *connect.Request[videov1.CancelUploadRequest],
) (*connect.Response[videov1.CancelUploadResponse], error) {
	userID, err := getUserIDFromContext(ctx)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	videoID, err := uuid.Parse(req.Msg.GetVideoId())
	if err != nil {
		return nil, errutil.NewInvalidArgumentError("invalid video_id")
	}

	if err := h.videoService.CancelUpload(ctx, videoID, userID); err != nil {
		return nil, errutil.ToConnectError(err)
	}

	return connect.NewResponse(&videov1.CancelUploadResponse{
		Success: true,
	}), nil
}

// UploadVideoDirect handles direct video upload (fallback)
func (h *VideoServiceHandler) UploadVideoDirect(
	ctx context.Context,
	req *connect.Request[videov1.UploadVideoDirectRequest],
) (*connect.Response[videov1.UploadVideoDirectResponse], error) {
	userID, err := getUserIDFromContext(ctx)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	input := service.UploadVideoDirectInput{
		UserID:      userID,
		VideoData:   req.Msg.GetVideoData(),
		Filename:    req.Msg.GetFilename(),
		ContentType: req.Msg.GetContentType(),
		Hashtags:    req.Msg.GetHashtags(),
		Mentions:    req.Msg.GetMentions(),
	}

	if req.Msg.Description != nil {
		input.Description = req.Msg.Description
	}
	if req.Msg.Visibility != nil {
		input.Visibility = visibilityToString(*req.Msg.Visibility)
	}
	if req.Msg.GetLocation() != nil {
		input.Location = &models.Location{
			Latitude:  req.Msg.GetLocation().GetLatitude(),
			Longitude: req.Msg.GetLocation().GetLongitude(),
			PlaceName: req.Msg.GetLocation().GetPlaceName(),
			PlaceID:   req.Msg.GetLocation().GetPlaceId(),
		}
	}
	if req.Msg.SoundId != nil {
		soundID, err := uuid.Parse(*req.Msg.SoundId)
		if err == nil {
			input.SoundID = &soundID
		}
	}
	if req.Msg.SoundStartMs != nil {
		input.SoundStartMs = req.Msg.SoundStartMs
	}

	output, err := h.videoService.UploadVideoDirect(ctx, input)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	resp := &videov1.UploadVideoDirectResponse{
		Video:           videoToProto(output.Video, h.cdnDomain),
		ProcessingJobId: output.ProcessingJobID,
	}

	return connect.NewResponse(resp), nil
}

// InitiateThumbnailUpload initiates a thumbnail upload
func (h *VideoServiceHandler) InitiateThumbnailUpload(
	ctx context.Context,
	req *connect.Request[videov1.InitiateThumbnailUploadRequest],
) (*connect.Response[videov1.InitiateThumbnailUploadResponse], error) {
	userID, err := getUserIDFromContext(ctx)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	videoID, err := uuid.Parse(req.Msg.GetVideoId())
	if err != nil {
		return nil, errutil.NewInvalidArgumentError("invalid video_id")
	}

	input := service.InitiateThumbnailUploadInput{
		VideoID:     videoID,
		UserID:      userID,
		Filename:    req.Msg.GetFilename(),
		FileSize:    req.Msg.GetFileSize(),
		ContentType: req.Msg.GetContentType(),
	}

	output, err := h.videoService.InitiateThumbnailUpload(ctx, input)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	resp := &videov1.InitiateThumbnailUploadResponse{
		UploadUrl: output.UploadURL,
		Headers:   output.Headers,
		ExpiresAt: output.ExpiresAt.Unix(),
	}

	return connect.NewResponse(resp), nil
}

// ConfirmThumbnailUpload confirms a thumbnail upload
func (h *VideoServiceHandler) ConfirmThumbnailUpload(
	ctx context.Context,
	req *connect.Request[videov1.ConfirmThumbnailUploadRequest],
) (*connect.Response[videov1.ConfirmThumbnailUploadResponse], error) {
	userID, err := getUserIDFromContext(ctx)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	videoID, err := uuid.Parse(req.Msg.GetVideoId())
	if err != nil {
		return nil, errutil.NewInvalidArgumentError("invalid video_id")
	}

	input := service.ConfirmThumbnailUploadInput{
		VideoID: videoID,
		UserID:  userID,
		ETag:    req.Msg.GetEtag(),
	}

	video, err := h.videoService.ConfirmThumbnailUpload(ctx, input)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	resp := &videov1.ConfirmThumbnailUploadResponse{
		Video: videoToProto(video, h.cdnDomain),
	}

	return connect.NewResponse(resp), nil
}

// UploadThumbnailDirect handles direct thumbnail upload (fallback)
func (h *VideoServiceHandler) UploadThumbnailDirect(
	ctx context.Context,
	req *connect.Request[videov1.UploadThumbnailDirectRequest],
) (*connect.Response[videov1.UploadThumbnailDirectResponse], error) {
	userID, err := getUserIDFromContext(ctx)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	videoID, err := uuid.Parse(req.Msg.GetVideoId())
	if err != nil {
		return nil, errutil.NewInvalidArgumentError("invalid video_id")
	}

	input := service.UploadThumbnailDirectInput{
		VideoID:       videoID,
		UserID:        userID,
		ThumbnailData: req.Msg.GetThumbnailData(),
		Filename:      req.Msg.GetFilename(),
		ContentType:   req.Msg.GetContentType(),
	}

	video, err := h.videoService.UploadThumbnailDirect(ctx, input)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	resp := &videov1.UploadThumbnailDirectResponse{
		Video: videoToProto(video, h.cdnDomain),
	}

	return connect.NewResponse(resp), nil
}

// GetVideo retrieves a video by ID
func (h *VideoServiceHandler) GetVideo(
	ctx context.Context,
	req *connect.Request[videov1.GetVideoRequest],
) (*connect.Response[videov1.GetVideoResponse], error) {
	videoID, err := uuid.Parse(req.Msg.GetId())
	if err != nil {
		return nil, errutil.NewInvalidArgumentError("invalid video id")
	}

	userID := optionalUserIDFromContext(ctx)

	video, err := h.videoService.GetVideoByID(ctx, videoID, userID)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	resp := &videov1.GetVideoResponse{
		Video: videoToProto(video, h.cdnDomain),
	}

	return connect.NewResponse(resp), nil
}

// UpdateVideo updates a video's metadata
func (h *VideoServiceHandler) UpdateVideo(
	ctx context.Context,
	req *connect.Request[videov1.UpdateVideoRequest],
) (*connect.Response[videov1.UpdateVideoResponse], error) {
	userID, err := getUserIDFromContext(ctx)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	videoID, err := uuid.Parse(req.Msg.GetId())
	if err != nil {
		return nil, errutil.NewInvalidArgumentError("invalid video id")
	}

	input := service.UpdateVideoInput{
		ID:       videoID,
		UserID:   userID,
		Hashtags: req.Msg.GetHashtags(),
		Mentions: req.Msg.GetMentions(),
	}

	if req.Msg.Description != nil {
		input.Description = req.Msg.Description
	}
	if req.Msg.Visibility != nil {
		visibility := visibilityToString(*req.Msg.Visibility)
		input.Visibility = &visibility
	}
	if req.Msg.GetLocation() != nil {
		input.Location = &models.Location{
			Latitude:  req.Msg.GetLocation().GetLatitude(),
			Longitude: req.Msg.GetLocation().GetLongitude(),
			PlaceName: req.Msg.GetLocation().GetPlaceName(),
			PlaceID:   req.Msg.GetLocation().GetPlaceId(),
		}
	}

	video, err := h.videoService.UpdateVideo(ctx, input)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	resp := &videov1.UpdateVideoResponse{
		Video: videoToProto(video, h.cdnDomain),
	}

	return connect.NewResponse(resp), nil
}

// DeleteVideo deletes a video
func (h *VideoServiceHandler) DeleteVideo(
	ctx context.Context,
	req *connect.Request[videov1.DeleteVideoRequest],
) (*connect.Response[videov1.DeleteVideoResponse], error) {
	userID, err := getUserIDFromContext(ctx)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	videoID, err := uuid.Parse(req.Msg.GetId())
	if err != nil {
		return nil, errutil.NewInvalidArgumentError("invalid video id")
	}

	if err := h.videoService.DeleteVideo(ctx, videoID, userID); err != nil {
		return nil, errutil.ToConnectError(err)
	}

	return connect.NewResponse(&videov1.DeleteVideoResponse{
		Success: true,
	}), nil
}

// GetUserVideos retrieves videos for a specific user
func (h *VideoServiceHandler) GetUserVideos(
	ctx context.Context,
	req *connect.Request[videov1.GetUserVideosRequest],
) (*connect.Response[videov1.GetUserVideosResponse], error) {
	userID, err := uuid.Parse(req.Msg.GetUserId())
	if err != nil {
		return nil, errutil.NewInvalidArgumentError("invalid user_id")
	}

	requestingUserID := optionalUserIDFromContext(ctx)

	var visibility *string
	if req.Msg.Visibility != nil {
		v := visibilityToString(*req.Msg.Visibility)
		visibility = &v
	}

	limit, offset := paginationFromRequest(req.Msg.GetPagination())

	videos, total, err := h.videoService.ListUserVideos(ctx, userID, requestingUserID, visibility, limit, offset)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	resp := &videov1.GetUserVideosResponse{
		Videos:     videosToProto(videos, h.cdnDomain),
		Pagination: paginationResponse(limit, offset, total),
	}

	return connect.NewResponse(resp), nil
}

// ListVideos lists public videos
func (h *VideoServiceHandler) ListVideos(
	ctx context.Context,
	req *connect.Request[videov1.ListVideosRequest],
) (*connect.Response[videov1.ListVideosResponse], error) {
	limit, offset := paginationFromRequest(req.Msg.GetPagination())

	videos, total, err := h.videoService.ListPublicVideos(ctx, limit, offset)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	resp := &videov1.ListVideosResponse{
		Videos:     videosToProto(videos, h.cdnDomain),
		Pagination: paginationResponse(limit, offset, total),
	}

	return connect.NewResponse(resp), nil
}

// GetVideosByHashtag retrieves videos with a specific hashtag
func (h *VideoServiceHandler) GetVideosByHashtag(
	ctx context.Context,
	req *connect.Request[videov1.GetVideosByHashtagRequest],
) (*connect.Response[videov1.GetVideosByHashtagResponse], error) {
	limit, offset := paginationFromRequest(req.Msg.GetPagination())

	videos, total, err := h.videoService.GetVideosByHashtag(ctx, req.Msg.GetHashtag(), limit, offset)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	resp := &videov1.GetVideosByHashtagResponse{
		Videos:      videosToProto(videos, h.cdnDomain),
		Pagination:  paginationResponse(limit, offset, total),
		TotalVideos: total,
	}

	return connect.NewResponse(resp), nil
}

// GetVideosByLocation retrieves videos near a location
func (h *VideoServiceHandler) GetVideosByLocation(
	ctx context.Context,
	req *connect.Request[videov1.GetVideosByLocationRequest],
) (*connect.Response[videov1.GetVideosByLocationResponse], error) {
	limit, offset := paginationFromRequest(req.Msg.GetPagination())

	videos, total, err := h.videoService.GetVideosByLocation(
		ctx,
		req.Msg.GetLatitude(),
		req.Msg.GetLongitude(),
		req.Msg.GetRadiusKm(),
		limit,
		offset,
	)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	resp := &videov1.GetVideosByLocationResponse{
		Videos:     videosToProto(videos, h.cdnDomain),
		Pagination: paginationResponse(limit, offset, total),
	}

	return connect.NewResponse(resp), nil
}

// SearchVideos searches videos
func (h *VideoServiceHandler) SearchVideos(
	ctx context.Context,
	req *connect.Request[videov1.SearchVideosRequest],
) (*connect.Response[videov1.SearchVideosResponse], error) {
	limit, offset := paginationFromRequest(req.Msg.GetPagination())

	videos, total, err := h.videoService.SearchVideos(ctx, req.Msg.GetQuery(), limit, offset)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	resp := &videov1.SearchVideosResponse{
		Videos:     videosToProto(videos, h.cdnDomain),
		Pagination: paginationResponse(limit, offset, total),
	}

	return connect.NewResponse(resp), nil
}

// GetSound retrieves a sound by ID
func (h *VideoServiceHandler) GetSound(
	ctx context.Context,
	req *connect.Request[videov1.GetSoundRequest],
) (*connect.Response[videov1.GetSoundResponse], error) {
	soundID, err := uuid.Parse(req.Msg.GetId())
	if err != nil {
		return nil, errutil.NewInvalidArgumentError("invalid sound id")
	}

	sound, err := h.videoService.GetSound(ctx, soundID)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	resp := &videov1.GetSoundResponse{
		Sound: soundToProto(sound),
	}

	return connect.NewResponse(resp), nil
}

// GetVideosBySound retrieves videos using a specific sound
func (h *VideoServiceHandler) GetVideosBySound(
	ctx context.Context,
	req *connect.Request[videov1.GetVideosBySoundRequest],
) (*connect.Response[videov1.GetVideosBySoundResponse], error) {
	soundID, err := uuid.Parse(req.Msg.GetSoundId())
	if err != nil {
		return nil, errutil.NewInvalidArgumentError("invalid sound_id")
	}

	limit, offset := paginationFromRequest(req.Msg.GetPagination())

	sound, videos, total, err := h.videoService.GetVideosBySound(ctx, soundID, limit, offset)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	resp := &videov1.GetVideosBySoundResponse{
		Sound:      soundToProto(sound),
		Videos:     videosToProto(videos, h.cdnDomain),
		Pagination: paginationResponse(limit, offset, total),
	}

	return connect.NewResponse(resp), nil
}

// GetTrendingSounds retrieves trending sounds
func (h *VideoServiceHandler) GetTrendingSounds(
	ctx context.Context,
	req *connect.Request[videov1.GetTrendingSoundsRequest],
) (*connect.Response[videov1.GetTrendingSoundsResponse], error) {
	sounds, err := h.videoService.GetTrendingSounds(ctx, int(req.Msg.GetLimit()))
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	resp := &videov1.GetTrendingSoundsResponse{
		Sounds: soundsToProto(sounds),
	}

	return connect.NewResponse(resp), nil
}

// SearchSounds searches sounds
func (h *VideoServiceHandler) SearchSounds(
	ctx context.Context,
	req *connect.Request[videov1.SearchSoundsRequest],
) (*connect.Response[videov1.SearchSoundsResponse], error) {
	limit, offset := paginationFromRequest(req.Msg.GetPagination())

	sounds, total, err := h.videoService.SearchSounds(ctx, req.Msg.GetQuery(), limit, offset)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	resp := &videov1.SearchSoundsResponse{
		Sounds:     soundsToProto(sounds),
		Pagination: paginationResponse(limit, offset, total),
	}

	return connect.NewResponse(resp), nil
}

// SearchHashtags searches hashtags
func (h *VideoServiceHandler) SearchHashtags(
	ctx context.Context,
	req *connect.Request[videov1.SearchHashtagsRequest],
) (*connect.Response[videov1.SearchHashtagsResponse], error) {
	limit := int(req.Msg.GetLimit())
	if limit <= 0 {
		limit = 20
	}

	hashtags, err := h.videoService.SearchHashtags(ctx, req.Msg.GetQuery(), limit)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	resp := &videov1.SearchHashtagsResponse{
		Hashtags: hashtagsToProto(hashtags),
	}

	return connect.NewResponse(resp), nil
}

// GetProcessingStatus retrieves processing status
func (h *VideoServiceHandler) GetProcessingStatus(
	ctx context.Context,
	req *connect.Request[videov1.GetProcessingStatusRequest],
) (*connect.Response[videov1.GetProcessingStatusResponse], error) {
	userID, err := getUserIDFromContext(ctx)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	videoID, err := uuid.Parse(req.Msg.GetVideoId())
	if err != nil {
		return nil, errutil.NewInvalidArgumentError("invalid video_id")
	}

	status, err := h.videoService.GetProcessingStatus(ctx, videoID, userID)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	resp := &videov1.GetProcessingStatusResponse{
		VideoId:      status.VideoID.String(),
		Status:       processingStatusToProto(status.Status),
		Progress:     status.Progress,
		ErrorMessage: status.ErrorMessage,
		Files:        videoFilesToProto(status.Files),
		StartedAt:    status.StartedAt.Unix(),
	}

	if status.CompletedAt != nil {
		resp.CompletedAt = status.CompletedAt.Unix()
	}

	return connect.NewResponse(resp), nil
}

// GetPlaybackURLs retrieves playback URLs
func (h *VideoServiceHandler) GetPlaybackURLs(
	ctx context.Context,
	req *connect.Request[videov1.GetPlaybackURLsRequest],
) (*connect.Response[videov1.GetPlaybackURLsResponse], error) {
	videoID, err := uuid.Parse(req.Msg.GetVideoId())
	if err != nil {
		return nil, errutil.NewInvalidArgumentError("invalid video_id")
	}

	userID := optionalUserIDFromContext(ctx)

	urls, err := h.videoService.GetPlaybackURLs(ctx, videoID, userID)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	qualities := make([]*videov1.VideoQuality, len(urls.Qualities))
	for i, q := range urls.Qualities {
		qualities[i] = &videov1.VideoQuality{
			Quality:  q.Quality,
			Url:      q.URL,
			Width:    q.Width,
			Height:   q.Height,
			Bitrate:  q.Bitrate,
			FileSize: q.FileSize,
		}
	}

	resp := &videov1.GetPlaybackURLsResponse{
		VideoId:      urls.VideoID.String(),
		Qualities:    qualities,
		HlsUrl:       urls.HlsUrl,
		ThumbnailUrl: urls.ThumbnailUrl,
		PreviewUrl:   urls.PreviewUrl,
		VttUrl:       urls.VttUrl,
	}

	// Set cookie for HLS playback if token is present
	if urls.Token != "" {
		res := connect.NewResponse(resp)
		// Set a secure cookie for the media domain
		// Note: For this cookie to be useful to the player, the API response must be CORS allowed
		// and the client must handle credentials.
		cookie := fmt.Sprintf("vihi_media_token=%s; Path=/; Max-Age=21600; Secure; SameSite=None", urls.Token)
		res.Header().Set("Set-Cookie", cookie)
		return res, nil
	}

	return connect.NewResponse(resp), nil
}

// GetVideoStats retrieves video stats
func (h *VideoServiceHandler) GetVideoStats(
	ctx context.Context,
	req *connect.Request[videov1.GetVideoStatsRequest],
) (*connect.Response[videov1.GetVideoStatsResponse], error) {
	videoID, err := uuid.Parse(req.Msg.GetId())
	if err != nil {
		return nil, errutil.NewInvalidArgumentError("invalid video id")
	}

	userID := optionalUserIDFromContext(ctx)

	video, err := h.videoService.GetVideoByID(ctx, videoID, userID)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	resp := &videov1.GetVideoStatsResponse{
		ViewCount:    video.ViewCount,
		LikeCount:    video.LikeCount,
		CommentCount: video.CommentCount,
		ShareCount:   video.ShareCount,
		SaveCount:    video.SaveCount,
	}

	return connect.NewResponse(resp), nil
}

// IncrementViewCount increments the view count
func (h *VideoServiceHandler) IncrementViewCount(
	ctx context.Context,
	req *connect.Request[videov1.IncrementViewCountRequest],
) (*connect.Response[videov1.IncrementViewCountResponse], error) {
	videoID, err := uuid.Parse(req.Msg.GetVideoId())
	if err != nil {
		return nil, errutil.NewInvalidArgumentError("invalid video_id")
	}

	var viewerID *uuid.UUID
	if req.Msg.GetViewerId() != "" {
		id, err := uuid.Parse(req.Msg.GetViewerId())
		if err == nil {
			viewerID = &id
		}
	}

	count, err := h.videoService.IncrementViewCount(ctx, videoID, viewerID)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	return connect.NewResponse(&videov1.IncrementViewCountResponse{
		ViewCount: count,
	}), nil
}

// =========================================================================
// Internal RPCs (Service-to-Service only)
// =========================================================================

// UpdateVideoStatus updates the processing status of a video (called by media-service)
func (h *VideoServiceHandler) UpdateVideoStatus(
	ctx context.Context,
	req *connect.Request[videov1.UpdateVideoStatusRequest],
) (*connect.Response[videov1.UpdateVideoStatusResponse], error) {
	// TODO: Add service-to-service authentication check
	// For now, we trust that this is only called by media-service

	videoID, err := uuid.Parse(req.Msg.GetVideoId())
	if err != nil {
		return nil, errutil.NewInvalidArgumentError("invalid video_id")
	}

	// Convert proto status to string
	status := statusFromProto(req.Msg.GetStatus())
	if status == "" {
		return nil, errutil.NewInvalidArgumentError("invalid status")
	}

	input := service.UpdateVideoStatusInput{
		VideoID: videoID,
		Status:  status,
	}

	if req.Msg.ErrorMessage != nil {
		input.ErrorMessage = req.Msg.ErrorMessage
	}

	err = h.videoService.UpdateVideoStatus(ctx, input)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	return connect.NewResponse(&videov1.UpdateVideoStatusResponse{
		Success: true,
	}), nil
}

// AddVideoFile registers a processed video file (called by media-service)
func (h *VideoServiceHandler) AddVideoFile(
	ctx context.Context,
	req *connect.Request[videov1.AddVideoFileRequest],
) (*connect.Response[videov1.AddVideoFileResponse], error) {
	// TODO: Add service-to-service authentication check

	videoID, err := uuid.Parse(req.Msg.GetVideoId())
	if err != nil {
		return nil, errutil.NewInvalidArgumentError("invalid video_id")
	}

	input := service.AddVideoFileInput{
		VideoID:  videoID,
		FileType: req.Msg.GetFileType(),
		S3Bucket: req.Msg.GetS3Bucket(),
		S3Key:    req.Msg.GetS3Key(),
		FileSize: req.Msg.GetFileSize(),
	}

	if req.Msg.Quality != nil {
		input.Quality = req.Msg.Quality
	}
	if req.Msg.DurationMs != nil {
		input.DurationMs = req.Msg.DurationMs
	}
	if req.Msg.Width != nil {
		input.Width = req.Msg.Width
	}
	if req.Msg.Height != nil {
		input.Height = req.Msg.Height
	}
	if req.Msg.Bitrate != nil {
		input.Bitrate = req.Msg.Bitrate
	}

	fileID, err := h.videoService.AddVideoFile(ctx, input)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	return connect.NewResponse(&videov1.AddVideoFileResponse{
		Success: true,
		FileId:  fileID.String(),
	}), nil
}

// BatchAddVideoFiles registers multiple processed video files (called by media-service)
func (h *VideoServiceHandler) BatchAddVideoFiles(
	ctx context.Context,
	req *connect.Request[videov1.BatchAddVideoFilesRequest],
) (*connect.Response[videov1.BatchAddVideoFilesResponse], error) {
	// TODO: Add service-to-service authentication check

	videoID, err := uuid.Parse(req.Msg.GetVideoId())
	if err != nil {
		return nil, errutil.NewInvalidArgumentError("invalid video_id")
	}

	// Convert proto files to service input
	files := make([]service.AddVideoFileInput, len(req.Msg.GetFiles()))
	for i, f := range req.Msg.GetFiles() {
		files[i] = service.AddVideoFileInput{
			VideoID:  videoID,
			FileType: f.GetFileType(),
			S3Bucket: f.GetS3Bucket(),
			S3Key:    f.GetS3Key(),
			FileSize: f.GetFileSize(),
		}
		if f.Quality != nil {
			files[i].Quality = f.Quality
		}
		if f.DurationMs != nil {
			files[i].DurationMs = f.DurationMs
		}
		if f.Width != nil {
			files[i].Width = f.Width
		}
		if f.Height != nil {
			files[i].Height = f.Height
		}
		if f.Bitrate != nil {
			files[i].Bitrate = f.Bitrate
		}
	}

	input := service.BatchAddVideoFilesInput{
		VideoID: videoID,
		Files:   files,
	}

	filesAdded, err := h.videoService.BatchAddVideoFiles(ctx, input)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	return connect.NewResponse(&videov1.BatchAddVideoFilesResponse{
		Success:    true,
		FilesAdded: int32(filesAdded),
	}), nil
}

// Helper functions for proto conversion

func videoToProto(v *models.Video, cdnDomain string) *videov1.Video {
	if v == nil {
		return nil
	}

	proto := &videov1.Video{
		Id:           v.ID.String(),
		UserId:       v.UserID.String(),
		Status:       statusToProto(v.Status),
		Visibility:   visibilityToProto(v.Visibility),
		ViewCount:    v.ViewCount,
		LikeCount:    v.LikeCount,
		CommentCount: v.CommentCount,
		ShareCount:   v.ShareCount,
		SaveCount:    v.SaveCount,
		CreatedAt:    v.CreatedAt.Unix(),
		Hashtags:     v.Hashtags,
		Mentions:     v.Mentions,
	}

	// Add metadata_json if metadata is present
	if len(v.Metadata) > 0 {
		if jsonData, err := json.Marshal(v.Metadata); err == nil {
			proto.MetadataJson = string(jsonData)
		}
	}

	if v.Description != nil {
		proto.Description = *v.Description
	}
	if v.DurationMs != nil {
		proto.DurationMs = *v.DurationMs
	}
	if v.PublishedAt != nil {
		proto.PublishedAt = v.PublishedAt.Unix()
	}

	// Set URLs from files
	// Use CDN domain for URLs
	baseURL := fmt.Sprintf("https://%s", cdnDomain)
	if cdnDomain == "" {
		// Fallback for local development or if not configured
		baseURL = ""
	}

	// Helper to generate URL
	generateURL := func(key string) string {
		if baseURL == "" {
			// Fallback logic if needed, but ideally we should always have a CDN domain or use a local S3 endpoint
			return fmt.Sprintf("https://s3.amazonaws.com/%s", key) // Broken fallback but compatible with old behavior
		}
		return fmt.Sprintf("%s/%s", baseURL, key)
	}

	// Find thumbnail
	for _, f := range v.Files {
		if f.FileType == models.FileTypeThumbnail {
			proto.ThumbnailUrl = generateURL(f.S3Key)
			break
		}
	}

	// Find primary video URL
	// Prefer HLS, then highest quality progressive
	for _, f := range v.Files {
		if f.FileType == models.FileTypeHLS {
			proto.VideoUrl = generateURL(f.S3Key)
			break
		}
	}
	if proto.VideoUrl == "" {
		for _, f := range v.Files {
			if f.FileType == models.FileTypeSource || f.FileType == models.FileTypeProgressive {
				proto.VideoUrl = generateURL(f.S3Key)
				break
			}
		}
	}

	// Set location if available
	if v.LocationLat != nil && v.LocationLng != nil {
		proto.Location = &videov1.Location{
			Latitude:  *v.LocationLat,
			Longitude: *v.LocationLng,
		}
		if v.PlaceName != nil {
			proto.Location.PlaceName = *v.PlaceName
		}
		if v.PlaceID != nil {
			proto.Location.PlaceId = *v.PlaceID
		}
	}

	// Set sound if available
	if v.Sound != nil {
		proto.Sound = soundToProto(v.Sound)
	}

	// Set creator if available
	if v.Creator != nil {
		proto.Creator = &videov1.UserSummary{
			Id:        v.Creator.ID.String(),
			Username:  v.Creator.Username,
			AvatarUrl: v.Creator.AvatarURL,
		}
	}

	// Set quality options
	qualities := make([]*videov1.VideoQuality, 0)
	for _, f := range v.Files {
		if f.FileType == models.FileTypeProgressive || f.FileType == models.FileTypeSource {
			q := &videov1.VideoQuality{
				Url: generateURL(f.S3Key),
			}
			if f.Quality != nil {
				q.Quality = *f.Quality
			}
			if f.Width != nil {
				q.Width = *f.Width
			}
			if f.Height != nil {
				q.Height = *f.Height
			}
			if f.Bitrate != nil {
				q.Bitrate = *f.Bitrate
			}
			if f.FileSize != nil {
				q.FileSize = *f.FileSize
			}
			qualities = append(qualities, q)
		}
	}
	proto.Qualities = qualities

	return proto
}

func videosToProto(videos []*models.Video, cdnDomain string) []*videov1.Video {
	result := make([]*videov1.Video, len(videos))
	for i, v := range videos {
		result[i] = videoToProto(v, cdnDomain)
	}
	return result
}

func soundToProto(s *models.Sound) *videov1.Sound {
	if s == nil {
		return nil
	}

	proto := &videov1.Sound{
		Id:         s.ID.String(),
		Title:      s.Title,
		AudioUrl:   s.GetAudioURL(),
		UseCount:   s.UseCount,
		IsOriginal: s.IsOriginal,
		CoverUrl:   s.GetCoverURL(),
		CreatedAt:  s.CreatedAt.Unix(),
	}

	if s.Artist != nil {
		proto.Artist = *s.Artist
	}
	if s.OriginalVideoID != nil {
		proto.OriginalVideoId = s.OriginalVideoID.String()
	}
	if s.DurationMs != nil {
		proto.DurationMs = *s.DurationMs
	}

	return proto
}

func soundsToProto(sounds []*models.Sound) []*videov1.Sound {
	result := make([]*videov1.Sound, len(sounds))
	for i, s := range sounds {
		result[i] = soundToProto(s)
	}
	return result
}

func hashtagsToProto(hashtags []*models.Hashtag) []*videov1.Hashtag {
	result := make([]*videov1.Hashtag, len(hashtags))
	for i, h := range hashtags {
		result[i] = &videov1.Hashtag{
			Id:       h.ID.String(),
			Name:     h.Name,
			UseCount: h.UseCount,
		}
	}
	return result
}

func videoFilesToProto(files []*models.VideoFile) []*videov1.VideoFile {
	result := make([]*videov1.VideoFile, len(files))
	for i, f := range files {
		result[i] = &videov1.VideoFile{
			Id:               f.ID.String(),
			VideoId:          f.VideoID.String(),
			FileType:         f.FileType,
			S3Bucket:         f.S3Bucket,
			S3Key:            f.S3Key,
			ProcessingStatus: f.ProcessingStatus,
			CreatedAt:        f.CreatedAt.Unix(),
		}
		if f.Quality != nil {
			result[i].Quality = *f.Quality
		}
		if f.FileSize != nil {
			result[i].FileSize = *f.FileSize
		}
		if f.MimeType != nil {
			result[i].MimeType = *f.MimeType
		}
		if f.Width != nil {
			result[i].Width = *f.Width
		}
		if f.Height != nil {
			result[i].Height = *f.Height
		}
	}
	return result
}

func statusToProto(status string) videov1.VideoStatus {
	switch status {
	case models.VideoStatusPending:
		return videov1.VideoStatus_VIDEO_STATUS_PENDING
	case models.VideoStatusUploading:
		return videov1.VideoStatus_VIDEO_STATUS_UPLOADING
	case models.VideoStatusProcessing:
		return videov1.VideoStatus_VIDEO_STATUS_PROCESSING
	case models.VideoStatusReady:
		return videov1.VideoStatus_VIDEO_STATUS_READY
	case models.VideoStatusFailed:
		return videov1.VideoStatus_VIDEO_STATUS_FAILED
	case models.VideoStatusDeleted:
		return videov1.VideoStatus_VIDEO_STATUS_DELETED
	default:
		return videov1.VideoStatus_VIDEO_STATUS_UNSPECIFIED
	}
}

func statusFromProto(status videov1.VideoStatus) string {
	switch status {
	case videov1.VideoStatus_VIDEO_STATUS_PENDING:
		return models.VideoStatusPending
	case videov1.VideoStatus_VIDEO_STATUS_UPLOADING:
		return models.VideoStatusUploading
	case videov1.VideoStatus_VIDEO_STATUS_PROCESSING:
		return models.VideoStatusProcessing
	case videov1.VideoStatus_VIDEO_STATUS_READY:
		return models.VideoStatusReady
	case videov1.VideoStatus_VIDEO_STATUS_FAILED:
		return models.VideoStatusFailed
	case videov1.VideoStatus_VIDEO_STATUS_DELETED:
		return models.VideoStatusDeleted
	default:
		return ""
	}
}

func processingStatusToProto(status string) videov1.ProcessingStatus {
	switch status {
	case "queued":
		return videov1.ProcessingStatus_PROCESSING_STATUS_QUEUED
	case "processing":
		return videov1.ProcessingStatus_PROCESSING_STATUS_PROCESSING
	case "completed":
		return videov1.ProcessingStatus_PROCESSING_STATUS_COMPLETED
	case "failed":
		return videov1.ProcessingStatus_PROCESSING_STATUS_FAILED
	default:
		return videov1.ProcessingStatus_PROCESSING_STATUS_UNSPECIFIED
	}
}

func visibilityToProto(visibility string) videov1.VideoVisibility {
	switch visibility {
	case models.VideoVisibilityPublic:
		return videov1.VideoVisibility_VIDEO_VISIBILITY_PUBLIC
	case models.VideoVisibilityPrivate:
		return videov1.VideoVisibility_VIDEO_VISIBILITY_PRIVATE
	default:
		return videov1.VideoVisibility_VIDEO_VISIBILITY_UNSPECIFIED
	}
}

func visibilityToString(v videov1.VideoVisibility) string {
	switch v {
	case videov1.VideoVisibility_VIDEO_VISIBILITY_PUBLIC:
		return models.VideoVisibilityPublic
	case videov1.VideoVisibility_VIDEO_VISIBILITY_PRIVATE:
		return models.VideoVisibilityPrivate
	default:
		return models.VideoVisibilityPublic
	}
}

func paginationFromRequest(p *commonv1.PaginationRequest) (int, int) {
	if p == nil {
		return 20, 0
	}
	limit := int(p.GetPageSize())
	if limit <= 0 {
		limit = 20
	}
	offset := int((p.GetPage() - 1) * int32(limit))
	if offset < 0 {
		offset = 0
	}
	return limit, offset
}

func paginationResponse(limit, offset int, total int64) *commonv1.PaginationResponse {
	page := int32(1)
	if limit > 0 {
		page = int32(offset/limit) + 1
	}
	totalPages := int32(1)
	if limit > 0 && total > 0 {
		totalPages = int32((total + int64(limit) - 1) / int64(limit))
	}

	return &commonv1.PaginationResponse{
		TotalItems:  total,
		Page:        page,
		PageSize:    int32(limit),
		TotalPages:  totalPages,
		HasNext:     int64(page) < int64(totalPages),
		HasPrevious: page > 1,
	}
}

// Suppress unused import warning
var _ = fmt.Sprintf
