package tests

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	e2eGatewayURL  = "http://localhost:8000"
	e2eTestUserID  = "1df3efc7-d10b-4fc6-91fc-1791e20a840b"
	e2eAccessToken = "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJ1c2VyX2lkIjoiMWRmM2VmYzctZDEwYi00ZmM2LTkxZmMtMTc5MWUyMGE4NDBiIiwicm9sZSI6InVzZXIiLCJleHAiOjE3NjgxNTYyNjcsImlhdCI6MTc2ODA2OTg2N30.8R9jJ3_4o8In6SOkgBsz8aTziZSnBu4OuSXnTWUlMoU"
	testVideoPath  = "/Users/satish/Downloads/fashion_360_video.mp4"
)

type E2EInitiateUploadRequest struct {
	Filename    string   `json:"filename"`
	FileSize    int64    `json:"file_size"`
	ContentType string   `json:"content_type"`
	Description string   `json:"description"`
	Visibility  string   `json:"visibility"`
	Hashtags    []string `json:"hashtags"`
	Mentions    []string `json:"mentions"`
}

type E2EInitiateUploadResponse struct {
	VideoID     string            `json:"videoId"`
	UploadURL   string            `json:"uploadUrl"`
	Headers     map[string]string `json:"headers"`
	ExpiresAt   string            `json:"expiresAt"`
	IsMultipart bool              `json:"isMultipart"`
}

type E2EConfirmUploadRequest struct {
	VideoID string `json:"videoId"`
	ETag    string `json:"etag"`
}

type E2EConfirmUploadResponse struct {
	Video struct {
		ID          string `json:"id"`
		UserID      string `json:"userId"`
		Description string `json:"description"`
		Status      string `json:"status"`
		Visibility  string `json:"visibility"`
		CreatedAt   string `json:"createdAt"`
	} `json:"video"`
	ProcessingJobID string `json:"processingJobId"`
}

type E2EGetVideoResponse struct {
	Video struct {
		ID          string `json:"id"`
		UserID      string `json:"userId"`
		Description string `json:"description"`
		Status      string `json:"status"`
		Visibility  string `json:"visibility"`
		CreatedAt   string `json:"createdAt"`
	} `json:"video"`
}

func TestE2E_CompleteVideoUploadFlow(t *testing.T) {
	fmt.Println("\n========================================")
	fmt.Println("🎬 Starting E2E Video Upload Test")
	fmt.Println("========================================")

	// Step 1: Get video file info
	fileInfo, err := os.Stat(testVideoPath)
	require.NoError(t, err, "Test video file should exist")
	fileSize := fileInfo.Size()

	fmt.Printf("📹 Test Video: %s\n", testVideoPath)
	fmt.Printf("📦 File Size: %.2f MB (%d bytes)\n\n", float64(fileSize)/(1024*1024), fileSize)

	// Step 2: Call InitiateUpload
	fmt.Println("Step 1: Initiating Upload...")
	initiateReq := E2EInitiateUploadRequest{
		Filename:    "fashion_360_video.mp4",
		FileSize:    fileSize,
		ContentType: "video/mp4",
		Description: "E2E Test - Fashion 360 Video Upload",
		Visibility:  "VIDEO_VISIBILITY_PUBLIC",
		Hashtags:    []string{"fashion", "360video", "e2etest"},
		Mentions:    []string{},
	}

	initiateResp, err := sendE2EInitiateUpload(t, initiateReq)
	require.NoError(t, err, "InitiateUpload should succeed")
	require.NotNil(t, initiateResp, "InitiateUpload response should not be nil")

	videoID := initiateResp.VideoID
	uploadURL := initiateResp.UploadURL

	fmt.Printf("✅ InitiateUpload Success\n")
	fmt.Printf("   Video ID: %s\n", videoID)
	fmt.Printf("   Upload URL: %s\n", uploadURL)
	fmt.Printf("   Is Multipart: %v\n", initiateResp.IsMultipart)
	fmt.Printf("   Expires At: %s\n\n", initiateResp.ExpiresAt)

	assert.NotEmpty(t, videoID, "VideoID should not be empty")
	assert.NotEmpty(t, uploadURL, "UploadURL should not be empty")
	assert.False(t, initiateResp.IsMultipart, "Should be single upload for 2.4MB file")

	// Step 3: Upload actual video file to R2
	fmt.Println("Step 2: Uploading Video File to R2...")
	etag, err := uploadVideoToR2(t, uploadURL, testVideoPath, initiateResp.Headers)
	require.NoError(t, err, "Video upload to R2 should succeed")
	require.NotEmpty(t, etag, "ETag should not be empty")

	fmt.Printf("✅ R2 Upload Success\n")
	fmt.Printf("   ETag: %s\n\n", etag)

	// Step 4: Call ConfirmUpload
	fmt.Println("Step 3: Confirming Upload...")
	confirmReq := E2EConfirmUploadRequest{
		VideoID: videoID,
		ETag:    etag,
	}

	confirmResp, err := sendE2EConfirmUpload(t, confirmReq)
	require.NoError(t, err, "ConfirmUpload should succeed")
	require.NotNil(t, confirmResp, "ConfirmUpload response should not be nil")

	fmt.Printf("✅ ConfirmUpload Success\n")
	fmt.Printf("   Video ID: %s\n", confirmResp.Video.ID)
	fmt.Printf("   Status: %s\n", confirmResp.Video.Status)
	fmt.Printf("   Processing Job ID: %s\n\n", confirmResp.ProcessingJobID)

	// Step 5: Verify video status
	fmt.Println("Step 4: Verifying Video Status...")
	videoResp, err := getVideo(t, videoID)
	require.NoError(t, err, "GetVideo should succeed")
	require.NotNil(t, videoResp, "GetVideo response should not be nil")

	fmt.Printf("✅ Video Retrieved\n")
	fmt.Printf("   Video ID: %s\n", videoResp.Video.ID)
	fmt.Printf("   Status: %s\n", videoResp.Video.Status)
	fmt.Printf("   Description: %s\n", videoResp.Video.Description)
	fmt.Printf("   Created At: %s\n\n", videoResp.Video.CreatedAt)

	// Assertions
	assert.Equal(t, videoID, videoResp.Video.ID, "Video ID should match")
	assert.Equal(t, e2eTestUserID, videoResp.Video.UserID, "User ID should match")
	assert.NotEqual(t, "pending", videoResp.Video.Status, "Status should change from pending")

	fmt.Println("========================================")
	fmt.Println("✅ E2E Test Completed Successfully!")
	fmt.Println("========================================")
}

func sendE2EInitiateUpload(t *testing.T, reqBody E2EInitiateUploadRequest) (*E2EInitiateUploadResponse, error) {
	jsonData, err := json.Marshal(reqBody)
	require.NoError(t, err, "Failed to marshal request")

	req, err := http.NewRequest("POST", e2eGatewayURL+"/video.v1.VideoService/InitiateUpload",
		bytes.NewBuffer(jsonData))
	require.NoError(t, err, "Failed to create request")

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+e2eAccessToken)

	client := &http.Client{Timeout: 10 * time.Second}
	httpResp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer httpResp.Body.Close()

	if httpResp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(httpResp.Body)
		return nil, fmt.Errorf("InitiateUpload failed with status %d: %s", httpResp.StatusCode, string(body))
	}

	var resp E2EInitiateUploadResponse
	err = json.NewDecoder(httpResp.Body).Decode(&resp)
	if err != nil {
		return nil, err
	}

	return &resp, nil
}

func uploadVideoToR2(t *testing.T, uploadURL, filePath string, headers map[string]string) (string, error) {
	// Read video file
	fileData, err := os.ReadFile(filePath)
	require.NoError(t, err, "Failed to read video file")

	// Create PUT request to presigned URL
	req, err := http.NewRequest("PUT", uploadURL, bytes.NewReader(fileData))
	require.NoError(t, err, "Failed to create upload request")

	// Set headers from InitiateUpload response
	for key, value := range headers {
		req.Header.Set(key, value)
	}

	// Upload to R2
	client := &http.Client{Timeout: 60 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("failed to upload to R2: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		body, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("R2 upload failed with status %d: %s", resp.StatusCode, string(body))
	}

	// Get ETag from response
	etag := resp.Header.Get("ETag")
	if etag == "" {
		return "", fmt.Errorf("ETag not found in R2 response")
	}

	// Remove quotes from ETag if present
	etag = string(bytes.Trim([]byte(etag), "\""))

	return etag, nil
}

func sendE2EConfirmUpload(t *testing.T, reqBody E2EConfirmUploadRequest) (*E2EConfirmUploadResponse, error) {
	jsonData, err := json.Marshal(reqBody)
	require.NoError(t, err, "Failed to marshal request")

	req, err := http.NewRequest("POST", e2eGatewayURL+"/video.v1.VideoService/ConfirmUpload",
		bytes.NewBuffer(jsonData))
	require.NoError(t, err, "Failed to create request")

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+e2eAccessToken)

	client := &http.Client{Timeout: 10 * time.Second}
	httpResp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer httpResp.Body.Close()

	if httpResp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(httpResp.Body)
		return nil, fmt.Errorf("ConfirmUpload failed with status %d: %s", httpResp.StatusCode, string(body))
	}

	var resp E2EConfirmUploadResponse
	err = json.NewDecoder(httpResp.Body).Decode(&resp)
	if err != nil {
		return nil, err
	}

	return &resp, nil
}

func getVideo(t *testing.T, videoID string) (*E2EGetVideoResponse, error) {
	reqBody := map[string]string{"id": videoID}
	jsonData, err := json.Marshal(reqBody)
	require.NoError(t, err, "Failed to marshal request")

	req, err := http.NewRequest("POST", e2eGatewayURL+"/video.v1.VideoService/GetVideo",
		bytes.NewBuffer(jsonData))
	require.NoError(t, err, "Failed to create request")

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+e2eAccessToken)

	client := &http.Client{Timeout: 10 * time.Second}
	httpResp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer httpResp.Body.Close()

	if httpResp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(httpResp.Body)
		return nil, fmt.Errorf("GetVideo failed with status %d: %s", httpResp.StatusCode, string(body))
	}

	var resp E2EGetVideoResponse
	err = json.NewDecoder(httpResp.Body).Decode(&resp)
	if err != nil {
		return nil, err
	}

	return &resp, nil
}
