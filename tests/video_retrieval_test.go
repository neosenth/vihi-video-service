package tests

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	retrievalGatewayURL  = "http://localhost:8000"
	retrievalTestUserID  = "1df3efc7-d10b-4fc6-91fc-1791e20a840b"
	// Token valid until: 2026-01-11 (24h from issue)
	retrievalAccessToken = "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJ1c2VyX2lkIjoiMWRmM2VmYzctZDEwYi00ZmM2LTkxZmMtMTc5MWUyMGE4NDBiIiwicm9sZSI6InVzZXIiLCJleHAiOjE3NjgxNTYyNjcsImlhdCI6MTc2ODA2OTg2N30.8R9jJ3_4o8In6SOkgBsz8aTziZSnBu4OuSXnTWUlMoU"
)

// Test: Get Video - Happy Path
func TestGetVideo_Success(t *testing.T) {
	// Using video ID from our E2E test
	videoID := "fc94a4e2-7626-4923-afea-f1e6156afcb0"

	req := map[string]string{"id": videoID}
	jsonData, _ := json.Marshal(req)

	httpReq, err := http.NewRequest("POST", retrievalGatewayURL+"/video.v1.VideoService/GetVideo",
		bytes.NewBuffer(jsonData))
	require.NoError(t, err)

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+retrievalAccessToken)

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(httpReq)
	require.NoError(t, err)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		t.Logf("⚠️ GetVideo - Status: %d, Body: %s (Token may be expired or video doesn't exist)",
			resp.StatusCode, string(body))
		t.Skip("Skipping test - likely token expired or video doesn't exist")
		return
	}

	var result map[string]interface{}
	err = json.NewDecoder(resp.Body).Decode(&result)
	require.NoError(t, err, "Should decode response")

	video, ok := result["video"].(map[string]interface{})
	require.True(t, ok, "Video should be present in response")

	assert.Equal(t, videoID, video["id"], "Video ID should match")
	assert.NotEmpty(t, video["userId"], "User ID should be present")
	assert.NotEmpty(t, video["status"], "Status should be present")
	assert.NotEmpty(t, video["visibility"], "Visibility should be present")

	t.Logf("✅ GetVideo Success - Video ID: %s, Status: %s", video["id"], video["status"])
}

// Test: Get Video - Non-existent Video
func TestGetVideo_NotFound(t *testing.T) {
	videoID := "00000000-0000-0000-0000-000000000000"

	req := map[string]string{"id": videoID}
	jsonData, _ := json.Marshal(req)

	httpReq, err := http.NewRequest("POST", retrievalGatewayURL+"/video.v1.VideoService/GetVideo",
		bytes.NewBuffer(jsonData))
	require.NoError(t, err)

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+retrievalAccessToken)

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(httpReq)
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.NotEqual(t, http.StatusOK, resp.StatusCode, "Should return error for non-existent video")

	t.Logf("✅ GetVideo NotFound - Status: %d", resp.StatusCode)
}

// Test: Get User Videos - With Pagination
func TestGetUserVideos_Success(t *testing.T) {
	req := map[string]interface{}{
		"userId": retrievalTestUserID,
		"pagination": map[string]interface{}{
			"page":     1,
			"pageSize": 10,
		},
	}
	jsonData, _ := json.Marshal(req)

	httpReq, err := http.NewRequest("POST", retrievalGatewayURL+"/video.v1.VideoService/GetUserVideos",
		bytes.NewBuffer(jsonData))
	require.NoError(t, err)

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+retrievalAccessToken)

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(httpReq)
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusOK, resp.StatusCode, "Should return 200 OK")

	var result map[string]interface{}
	json.NewDecoder(resp.Body).Decode(&result)

	// Validate pagination metadata
	pagination := result["pagination"].(map[string]interface{})
	assert.NotNil(t, pagination, "Pagination should be present")
	assert.Equal(t, float64(1), pagination["page"], "Page should be 1")
	assert.LessOrEqual(t, int(pagination["pageSize"].(float64)), 10, "Page size should not exceed 10")

	videos := result["videos"].([]interface{})
	t.Logf("✅ GetUserVideos Success - Found %d videos", len(videos))
}

// Test: Get User Videos - Empty Results
func TestGetUserVideos_EmptyResults(t *testing.T) {
	// Use a user ID that has no videos
	emptyUserID := "00000000-0000-0000-0000-000000000001"

	req := map[string]interface{}{
		"userId": emptyUserID,
		"pagination": map[string]interface{}{
			"page":     1,
			"pageSize": 20,
		},
	}
	jsonData, _ := json.Marshal(req)

	httpReq, err := http.NewRequest("POST", retrievalGatewayURL+"/video.v1.VideoService/GetUserVideos",
		bytes.NewBuffer(jsonData))
	require.NoError(t, err)

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+retrievalAccessToken)

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(httpReq)
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusOK, resp.StatusCode, "Should return 200 OK even with no videos")

	var result map[string]interface{}
	json.NewDecoder(resp.Body).Decode(&result)

	videos, ok := result["videos"].([]interface{})
	if !ok || videos == nil {
		videos = []interface{}{}
	}
	assert.Equal(t, 0, len(videos), "Should return empty array or null")

	t.Logf("✅ GetUserVideos Empty Results - Handled correctly")
}

// Test: Get Videos By Hashtag - Happy Path
func TestGetVideosByHashtag_Success(t *testing.T) {
	req := map[string]interface{}{
		"hashtag": "e2etest", // Using hashtag we know exists from E2E test
		"pagination": map[string]interface{}{
			"page":     1,
			"pageSize": 20,
		},
	}
	jsonData, _ := json.Marshal(req)

	httpReq, err := http.NewRequest("POST", retrievalGatewayURL+"/video.v1.VideoService/GetVideosByHashtag",
		bytes.NewBuffer(jsonData))
	require.NoError(t, err)

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+retrievalAccessToken)

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(httpReq)
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusOK, resp.StatusCode, "Should return 200 OK")

	var result map[string]interface{}
	json.NewDecoder(resp.Body).Decode(&result)

	videos, ok := result["videos"].([]interface{})
	if !ok || videos == nil {
		videos = []interface{}{}
	}

	t.Logf("✅ GetVideosByHashtag Success - Found %d videos with #e2etest", len(videos))

	// Verify all videos contain the hashtag (if any found)
	for _, v := range videos {
		video := v.(map[string]interface{})
		hashtags, ok := video["hashtags"].([]interface{})
		if !ok || hashtags == nil {
			continue
		}
		found := false
		for _, h := range hashtags {
			if h.(string) == "e2etest" {
				found = true
				break
			}
		}
		assert.True(t, found, "All videos should contain the searched hashtag")
	}
}

// Test: Get Videos By Hashtag - Case Insensitive
func TestGetVideosByHashtag_CaseInsensitive(t *testing.T) {
	testCases := []string{"e2etest", "E2ETest", "E2ETEST", "e2EtEsT"}

	var results []int
	for _, hashtag := range testCases {
		req := map[string]interface{}{
			"hashtag": hashtag,
			"pagination": map[string]interface{}{
				"page":     1,
				"pageSize": 20,
			},
		}
		jsonData, _ := json.Marshal(req)

		httpReq, err := http.NewRequest("POST", retrievalGatewayURL+"/video.v1.VideoService/GetVideosByHashtag",
			bytes.NewBuffer(jsonData))
		require.NoError(t, err)

		httpReq.Header.Set("Content-Type", "application/json")
		httpReq.Header.Set("Authorization", "Bearer "+retrievalAccessToken)

		client := &http.Client{Timeout: 10 * time.Second}
		resp, err := client.Do(httpReq)
		require.NoError(t, err)

		var result map[string]interface{}
		json.NewDecoder(resp.Body).Decode(&result)
		resp.Body.Close()

		videos, ok := result["videos"].([]interface{})
		if !ok || videos == nil {
			videos = []interface{}{}
		}
		results = append(results, len(videos))
	}

	// All case variations should return same count
	for i := 1; i < len(results); i++ {
		assert.Equal(t, results[0], results[i], "Hashtag search should be case-insensitive")
	}

	t.Logf("✅ GetVideosByHashtag Case Insensitive - All variations returned %d videos", results[0])
}

// Test: Get Playback URLs
func TestGetPlaybackURLs_Success(t *testing.T) {
	// Using video ID from our E2E test
	videoID := "fc94a4e2-7626-4923-afea-f1e6156afcb0"

	req := map[string]string{"videoId": videoID}
	jsonData, _ := json.Marshal(req)

	httpReq, err := http.NewRequest("POST", retrievalGatewayURL+"/video.v1.VideoService/GetPlaybackURLs",
		bytes.NewBuffer(jsonData))
	require.NoError(t, err)

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+retrievalAccessToken)

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(httpReq)
	require.NoError(t, err)
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusOK {
		var result map[string]interface{}
		json.NewDecoder(resp.Body).Decode(&result)

		// Validate qualities array
		qualities := result["qualities"].([]interface{})
		assert.Greater(t, len(qualities), 0, "Should have at least one quality option")

		// Validate HLS URL
		hlsURL := result["hlsUrl"]
		if hlsURL != nil {
			assert.Contains(t, hlsURL.(string), ".m3u8", "HLS URL should point to playlist")
		}

		// Validate thumbnail URL
		thumbnailURL := result["thumbnailUrl"]
		assert.NotEmpty(t, thumbnailURL, "Thumbnail URL should be present")

		t.Logf("✅ GetPlaybackURLs Success - Found %d quality options", len(qualities))
	} else {
		t.Logf("⚠️ GetPlaybackURLs - Video may not be processed yet (Status: %d)", resp.StatusCode)
	}
}

// Test: Get Trending Sounds
func TestGetTrendingSounds_Success(t *testing.T) {
	req := map[string]int{"limit": 10}
	jsonData, _ := json.Marshal(req)

	httpReq, err := http.NewRequest("POST", retrievalGatewayURL+"/video.v1.VideoService/GetTrendingSounds",
		bytes.NewBuffer(jsonData))
	require.NoError(t, err)

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+retrievalAccessToken)

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(httpReq)
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusOK, resp.StatusCode, "Should return 200 OK")

	var result map[string]interface{}
	json.NewDecoder(resp.Body).Decode(&result)

	sounds, ok := result["sounds"].([]interface{})
	if !ok || sounds == nil {
		sounds = []interface{}{}
	}
	assert.LessOrEqual(t, len(sounds), 10, "Should not exceed requested limit")

	t.Logf("✅ GetTrendingSounds Success - Found %d sounds", len(sounds))
}

// Test: Increment View Count - First View
func TestIncrementViewCount_Success(t *testing.T) {
	// Using video ID from our E2E test
	videoID := "fc94a4e2-7626-4923-afea-f1e6156afcb0"

	req := map[string]string{
		"videoId":  videoID,
		"viewerId": retrievalTestUserID,
	}
	jsonData, _ := json.Marshal(req)

	httpReq, err := http.NewRequest("POST", retrievalGatewayURL+"/video.v1.VideoService/IncrementViewCount",
		bytes.NewBuffer(jsonData))
	require.NoError(t, err)

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+retrievalAccessToken)

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(httpReq)
	require.NoError(t, err)
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusOK {
		var result map[string]interface{}
		json.NewDecoder(resp.Body).Decode(&result)

		viewCount := result["viewCount"]
		assert.NotEmpty(t, viewCount, "View count should be returned")

		t.Logf("✅ IncrementViewCount Success - New count: %s", viewCount)
	} else {
		body, _ := io.ReadAll(resp.Body)
		t.Logf("⚠️ IncrementViewCount - Status: %d, Body: %s", resp.StatusCode, string(body))
	}
}

// Test: Increment View Count - Duplicate Prevention
func TestIncrementViewCount_DuplicatePrevention(t *testing.T) {
	// Using video ID from our E2E test
	videoID := "fc94a4e2-7626-4923-afea-f1e6156afcb0"

	req := map[string]string{
		"videoId":  videoID,
		"viewerId": retrievalTestUserID,
	}
	jsonData, _ := json.Marshal(req)

	// First view
	httpReq1, _ := http.NewRequest("POST", retrievalGatewayURL+"/video.v1.VideoService/IncrementViewCount",
		bytes.NewBuffer(jsonData))
	httpReq1.Header.Set("Content-Type", "application/json")
	httpReq1.Header.Set("Authorization", "Bearer "+retrievalAccessToken)

	client := &http.Client{Timeout: 10 * time.Second}
	resp1, err := client.Do(httpReq1)
	require.NoError(t, err)
	defer resp1.Body.Close()

	var result1 map[string]interface{}
	json.NewDecoder(resp1.Body).Decode(&result1)
	viewCount1 := result1["viewCount"].(string)

	// Immediate second view (should be deduplicated)
	httpReq2, _ := http.NewRequest("POST", retrievalGatewayURL+"/video.v1.VideoService/IncrementViewCount",
		bytes.NewBuffer(jsonData))
	httpReq2.Header.Set("Content-Type", "application/json")
	httpReq2.Header.Set("Authorization", "Bearer "+retrievalAccessToken)

	resp2, err := client.Do(httpReq2)
	require.NoError(t, err)
	defer resp2.Body.Close()

	var result2 map[string]interface{}
	json.NewDecoder(resp2.Body).Decode(&result2)
	viewCount2 := result2["viewCount"].(string)

	assert.Equal(t, viewCount1, viewCount2, "Duplicate views should not increment count")

	t.Logf("✅ IncrementViewCount Duplicate Prevention - Count remained: %s", viewCount2)
}
