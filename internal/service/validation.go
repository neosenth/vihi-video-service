package service

import (
	"fmt"
	"html"
	"regexp"
	"strings"

	"vihi-video-service/internal/models"
	"vihi-video-service/pkg/errutil"
)

const (
	MaxDescriptionLength = 5000
	MaxHashtagLength     = 50
	MaxHashtagCount      = 30
	MinFileSize          = 1 // 1 byte
	MinHashtagLength     = 1
)

var (
	// Hashtag can only contain alphanumeric, underscore, and hyphen
	hashtagRegex = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)

	// Filename validation - prevent directory traversal
	filenameRegex = regexp.MustCompile(`^[a-zA-Z0-9_.-]+$`)
)

// ValidateUploadInput validates upload request parameters
func ValidateUploadInput(
	filename string,
	fileSize int64,
	contentType string,
	description *string,
	hashtags []string,
	maxVideoSize int64,
) error {
	// Validate filename
	if filename == "" {
		return errutil.NewInvalidArgumentError("filename is required")
	}

	if len(filename) > 255 {
		return errutil.NewInvalidArgumentError("filename too long (max 255 chars)")
	}

	// Prevent directory traversal attacks
	if strings.Contains(filename, "..") || strings.Contains(filename, "/") || strings.Contains(filename, "\\") {
		return errutil.NewInvalidArgumentError("filename contains invalid characters")
	}

	// Validate file size
	if fileSize <= 0 {
		return errutil.NewInvalidArgumentError("file_size must be positive")
	}

	if fileSize > maxVideoSize {
		return errutil.NewInvalidArgumentError(fmt.Sprintf("file exceeds maximum size (%d MB)", maxVideoSize/(1024*1024)))
	}

	// Validate content type
	if !AllowedVideoContentTypes[contentType] {
		return errutil.ErrInvalidContentType
	}

	// Validate description
	if description != nil {
		if err := ValidateDescription(*description); err != nil {
			return err
		}
	}

	// Validate hashtags
	if err := ValidateHashtags(hashtags); err != nil {
		return err
	}

	return nil
}

// ValidateThumbnailInput validates thumbnail upload parameters
func ValidateThumbnailInput(
	filename string,
	fileSize int64,
	contentType string,
	maxThumbnailSize int64,
) error {
	// Validate filename
	if filename == "" {
		return errutil.NewInvalidArgumentError("filename is required")
	}

	if len(filename) > 255 {
		return errutil.NewInvalidArgumentError("filename too long (max 255 chars)")
	}

	// Prevent directory traversal
	if strings.Contains(filename, "..") || strings.Contains(filename, "/") || strings.Contains(filename, "\\") {
		return errutil.NewInvalidArgumentError("filename contains invalid characters")
	}

	// Validate file size
	if fileSize <= 0 {
		return errutil.NewInvalidArgumentError("file_size must be positive")
	}

	if fileSize > maxThumbnailSize {
		return errutil.NewInvalidArgumentError(fmt.Sprintf("thumbnail exceeds maximum size (%d MB)", maxThumbnailSize/(1024*1024)))
	}

	// Validate content type
	if !AllowedImageContentTypes[contentType] {
		return errutil.ErrInvalidContentType
	}

	return nil
}

// ValidateDescription validates and sanitizes video description
func ValidateDescription(description string) error {
	if len(description) > MaxDescriptionLength {
		return errutil.NewInvalidArgumentError(fmt.Sprintf("description too long (max %d chars)", MaxDescriptionLength))
	}

	// Check for null bytes (can cause issues in PostgreSQL)
	if strings.Contains(description, "\x00") {
		return errutil.NewInvalidArgumentError("description contains invalid characters")
	}

	return nil
}

// SanitizeDescription sanitizes description to prevent XSS
func SanitizeDescription(description string) string {
	if description == "" {
		return ""
	}

	// Escape HTML to prevent XSS attacks
	return html.EscapeString(description)
}

// ValidateHashtags validates hashtag format and count
func ValidateHashtags(hashtags []string) error {
	if len(hashtags) > MaxHashtagCount {
		return errutil.NewInvalidArgumentError(fmt.Sprintf("too many hashtags (max %d)", MaxHashtagCount))
	}

	for _, tag := range hashtags {
		if err := ValidateHashtag(tag); err != nil {
			return err
		}
	}

	return nil
}

// ValidateHashtag validates a single hashtag
func ValidateHashtag(tag string) error {
	if len(tag) < MinHashtagLength {
		return errutil.NewInvalidArgumentError("hashtag too short")
	}

	if len(tag) > MaxHashtagLength {
		return errutil.NewInvalidArgumentError(fmt.Sprintf("hashtag too long (max %d chars)", MaxHashtagLength))
	}

	// Only alphanumeric, underscore, hyphen allowed
	if !hashtagRegex.MatchString(tag) {
		return errutil.NewInvalidArgumentError(fmt.Sprintf("invalid hashtag format: %s (only alphanumeric, underscore, hyphen allowed)", tag))
	}

	// Prevent XSS attempts in hashtags
	if strings.Contains(tag, "<") || strings.Contains(tag, ">") || strings.Contains(tag, "&") {
		return errutil.NewInvalidArgumentError("hashtag contains invalid characters")
	}

	return nil
}

// ValidateVisibility validates visibility value
func ValidateVisibility(visibility string) error {
	validVisibilities := map[string]bool{
		models.VideoVisibilityPublic:  true,
		models.VideoVisibilityPrivate: true,
		// models.VideoVisibilityFriends:  true, // Not yet implemented in models
		// models.VideoVisibilityUnlisted: true, // Not yet implemented in models
	}

	if !validVisibilities[visibility] {
		return errutil.NewInvalidArgumentError(fmt.Sprintf("invalid visibility: %s", visibility))
	}

	return nil
}

// ValidatePagination validates pagination parameters
func ValidatePagination(limit, offset int, maxPageSize int) error {
	if limit < 0 {
		return errutil.NewInvalidArgumentError("limit cannot be negative")
	}

	if offset < 0 {
		return errutil.NewInvalidArgumentError("offset cannot be negative")
	}

	if limit > maxPageSize {
		return errutil.NewInvalidArgumentError(fmt.Sprintf("limit exceeds maximum (%d)", maxPageSize))
	}

	return nil
}
