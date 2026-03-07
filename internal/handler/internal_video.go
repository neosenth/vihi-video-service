package handler

import (
	"context"

	"connectrpc.com/connect"
	"github.com/google/uuid"

	"vihi-video-service/internal/service"
	"vihi-video-service/pkg/errutil"

	videov1 "git.xsenth.com/neosenth/vihi-gen-go/video/v1"
	"git.xsenth.com/neosenth/vihi-gen-go/video/v1/videov1connect"
)

// InternalVideoServiceHandler implements the InternalVideoService RPC handlers
type InternalVideoServiceHandler struct {
	videoService *service.VideoService
	cdnDomain    string
}

// NewInternalVideoServiceHandler creates a new internal video service handler
func NewInternalVideoServiceHandler(videoService *service.VideoService) *InternalVideoServiceHandler {
	return &InternalVideoServiceHandler{
		videoService: videoService,
		cdnDomain:    videoService.GetMediaCDNDomain(),
	}
}

// Ensure we implement the interface
var _ videov1connect.InternalVideoServiceHandler = (*InternalVideoServiceHandler)(nil)

// UpdateVideoStatus updates the processing status of a video (called by vihi-video-worker)
func (h *InternalVideoServiceHandler) UpdateVideoStatus(
	ctx context.Context,
	req *connect.Request[videov1.UpdateVideoStatusRequest],
) (*connect.Response[videov1.UpdateVideoStatusResponse], error) {
	// TODO: Add service-to-service authentication check
	// For now, we trust that this is only called by vihi-video-worker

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

// AddVideoFile registers a processed video file (called by vihi-video-worker)
func (h *InternalVideoServiceHandler) AddVideoFile(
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

// BatchAddVideoFiles registers multiple processed video files (called by vihi-video-worker)
func (h *InternalVideoServiceHandler) BatchAddVideoFiles(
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

// GetUserVideos (internal) - called by feed service for GetCreatorFeed. When requesting_user_id equals user_id (owner), returns all visibilities (including processing/draft).
func (h *InternalVideoServiceHandler) GetUserVideos(
	ctx context.Context,
	req *connect.Request[videov1.GetUserVideosRequest],
) (*connect.Response[videov1.GetUserVideosResponse], error) {
	userID, err := uuid.Parse(req.Msg.GetUserId())
	if err != nil {
		return nil, errutil.NewInvalidArgumentError("invalid user_id")
	}
	var visibility *string
	if req.Msg.Visibility != nil {
		v := visibilityToString(*req.Msg.Visibility)
		visibility = &v
	}
	limit, offset := paginationFromRequest(req.Msg.GetPagination())
	var requestingUserID *uuid.UUID
	if rid := req.Msg.GetRequestingUserId(); rid != "" {
		if reqID, err := uuid.Parse(rid); err == nil && reqID == userID {
			requestingUserID = &userID
		}
	}
	videos, total, err := h.videoService.ListUserVideos(ctx, userID, requestingUserID, visibility, limit, offset)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}
	return connect.NewResponse(&videov1.GetUserVideosResponse{
		Videos:     videosToProto(videos, h.cdnDomain),
		Pagination: paginationResponse(limit, offset, total),
	}), nil
}

// GetVideosByHashtag (internal) - called by feed/search services
func (h *InternalVideoServiceHandler) GetVideosByHashtag(
	ctx context.Context,
	req *connect.Request[videov1.GetVideosByHashtagRequest],
) (*connect.Response[videov1.GetVideosByHashtagResponse], error) {
	limit, offset := paginationFromRequest(req.Msg.GetPagination())
	videos, total, err := h.videoService.GetVideosByHashtag(ctx, req.Msg.GetHashtag(), limit, offset)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}
	return connect.NewResponse(&videov1.GetVideosByHashtagResponse{
		Videos:      videosToProto(videos, h.cdnDomain),
		Pagination:  paginationResponse(limit, offset, total),
		TotalVideos: total,
	}), nil
}

// GetVideosByLocation (internal)
func (h *InternalVideoServiceHandler) GetVideosByLocation(
	ctx context.Context,
	req *connect.Request[videov1.GetVideosByLocationRequest],
) (*connect.Response[videov1.GetVideosByLocationResponse], error) {
	limit, offset := paginationFromRequest(req.Msg.GetPagination())
	videos, total, err := h.videoService.GetVideosByLocation(ctx,
		req.Msg.GetLatitude(), req.Msg.GetLongitude(), req.Msg.GetRadiusKm(), limit, offset)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}
	return connect.NewResponse(&videov1.GetVideosByLocationResponse{
		Videos:     videosToProto(videos, h.cdnDomain),
		Pagination: paginationResponse(limit, offset, total),
	}), nil
}

// SearchVideos (internal)
func (h *InternalVideoServiceHandler) SearchVideos(
	ctx context.Context,
	req *connect.Request[videov1.SearchVideosRequest],
) (*connect.Response[videov1.SearchVideosResponse], error) {
	limit, offset := paginationFromRequest(req.Msg.GetPagination())
	videos, total, err := h.videoService.SearchVideos(ctx, req.Msg.GetQuery(), limit, offset)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}
	return connect.NewResponse(&videov1.SearchVideosResponse{
		Videos:     videosToProto(videos, h.cdnDomain),
		Pagination: paginationResponse(limit, offset, total),
	}), nil
}

// SearchHashtags (internal)
func (h *InternalVideoServiceHandler) SearchHashtags(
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
	return connect.NewResponse(&videov1.SearchHashtagsResponse{
		Hashtags: hashtagsToProto(hashtags),
	}), nil
}

// BatchGetPlaybackURLs (internal) - for feed enrichment. Returns playback URLs + caption per video_id.
func (h *InternalVideoServiceHandler) BatchGetPlaybackURLs(
	ctx context.Context,
	req *connect.Request[videov1.BatchGetPlaybackURLsRequest],
) (*connect.Response[videov1.BatchGetPlaybackURLsResponse], error) {
	if len(req.Msg.GetVideoIds()) == 0 {
		return connect.NewResponse(&videov1.BatchGetPlaybackURLsResponse{Entries: nil}), nil
	}
	videoIDs := make([]uuid.UUID, 0, len(req.Msg.GetVideoIds()))
	for _, id := range req.Msg.GetVideoIds() {
		if parsed, err := uuid.Parse(id); err == nil {
			videoIDs = append(videoIDs, parsed)
		}
	}
	entries, err := h.videoService.BatchGetPlaybackURLs(ctx, videoIDs)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}
	protoEntries := make([]*videov1.VideoPlaybackInfo, len(entries))
	for i, e := range entries {
		protoEntries[i] = &videov1.VideoPlaybackInfo{
			VideoId:      e.VideoID.String(),
			HlsUrl:       e.HlsUrl,
			ThumbnailUrl: e.ThumbnailUrl,
			VttUrl:       e.VttUrl,
			Caption:      e.Caption,
			PreviewUrl:   e.PreviewUrl,
		}
	}
	return connect.NewResponse(&videov1.BatchGetPlaybackURLsResponse{Entries: protoEntries}), nil
}
