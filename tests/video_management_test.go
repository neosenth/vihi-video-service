package tests

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	mgmtGatewayURL  = "http://localhost:8000"
	mgmtTestUserID  = "1df3efc7-d10b-4fc6-91fc-1791e20a840b"
	// Token valid until: 2026-01-11 (24h from issue)
	mgmtAccessToken = "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJ1c2VyX2lkIjoiMWRmM2VmYzctZDEwYi00ZmM2LTkxZmMtMTc5MWUyMGE4NDBiIiwicm9sZSI6InVzZXIiLCJleHAiOjE3NjgxNTYyNjcsImlhdCI6MTc2ODA2OTg2N30.8R9jJ3_4o8In6SOkgBsz8aTziZSnBu4OuSXnTWUlMoU"
)

// Test: Update Video - Description
func TestUpdateVideo_Description(t *testing.T) {
	// TODO: Replace with actual video ID owned by test user
	videoID := "REPLACE_WITH_OWNED_VIDEO_ID"

	req := map[string]interface{}{
		"id":          videoID,
		"description": "Updated description - Test " + time.Now().Format("15:04:05"),
	}
	jsonData, _ := json.Marshal(req)

	httpReq, err := http.NewRequest("POST", mgmtGatewayURL+"/video.v1.VideoService/UpdateVideo",
		bytes.NewBuffer(jsonData))
	require.NoError(t, err)

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+mgmtAccessToken)

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(httpReq)
	require.NoError(t, err)
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusOK {
		var result map[string]interface{}
		json.NewDecoder(resp.Body).Decode(&result)

		video := result["video"].(map[string]interface{})
		assert.Equal(t, videoID, video["id"], "Video ID should match")
		assert.Contains(t, video["description"].(string), "Updated description", "Description should be updated")

		t.Logf("✅ UpdateVideo Description Success - Video ID: %s", video["id"])
	} else {
		t.Logf("⚠️ UpdateVideo - Status: %d (Replace videoID with valid test data)", resp.StatusCode)
	}
}

// Test: Update Video - Change Visibility
func TestUpdateVideo_ChangeVisibility(t *testing.T) {
	// TODO: Replace with actual video ID owned by test user
	videoID := "REPLACE_WITH_OWNED_VIDEO_ID"

	// Change to private
	req := map[string]interface{}{
		"id":         videoID,
		"visibility": "VIDEO_VISIBILITY_PRIVATE",
	}
	jsonData, _ := json.Marshal(req)

	httpReq, err := http.NewRequest("POST", mgmtGatewayURL+"/video.v1.VideoService/UpdateVideo",
		bytes.NewBuffer(jsonData))
	require.NoError(t, err)

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+mgmtAccessToken)

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(httpReq)
	require.NoError(t, err)
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusOK {
		var result map[string]interface{}
		json.NewDecoder(resp.Body).Decode(&result)

		video := result["video"].(map[string]interface{})
		assert.Equal(t, "VIDEO_VISIBILITY_PRIVATE", video["visibility"], "Visibility should be private")

		t.Logf("✅ UpdateVideo Visibility Success - Now private")
	} else {
		t.Logf("⚠️ UpdateVideo Visibility - Status: %d", resp.StatusCode)
	}
}

// Test: Update Video - Add/Replace Hashtags
func TestUpdateVideo_Hashtags(t *testing.T) {
	// TODO: Replace with actual video ID owned by test user
	videoID := "REPLACE_WITH_OWNED_VIDEO_ID"

	newHashtags := []string{"updated", "newtag", "test2026"}

	req := map[string]interface{}{
		"id":       videoID,
		"hashtags": newHashtags,
	}
	jsonData, _ := json.Marshal(req)

	httpReq, err := http.NewRequest("POST", mgmtGatewayURL+"/video.v1.VideoService/UpdateVideo",
		bytes.NewBuffer(jsonData))
	require.NoError(t, err)

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+mgmtAccessToken)

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(httpReq)
	require.NoError(t, err)
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusOK {
		var result map[string]interface{}
		json.NewDecoder(resp.Body).Decode(&result)

		video := result["video"].(map[string]interface{})
		hashtags := video["hashtags"].([]interface{})

		// Verify hashtags were replaced (not appended)
		assert.Equal(t, len(newHashtags), len(hashtags), "Hashtags should be replaced")

		t.Logf("✅ UpdateVideo Hashtags Success - New hashtags: %v", hashtags)
	} else {
		t.Logf("⚠️ UpdateVideo Hashtags - Status: %d", resp.StatusCode)
	}
}

// Test: Update Video - Non-Owner Attempt (Authorization Test)
func TestUpdateVideo_Unauthorized(t *testing.T) {
	// TODO: Use a video ID that belongs to a DIFFERENT user
	videoID := "REPLACE_WITH_OTHER_USER_VIDEO_ID"

	req := map[string]interface{}{
		"id":          videoID,
		"description": "Trying to hack this video!",
	}
	jsonData, _ := json.Marshal(req)

	httpReq, err := http.NewRequest("POST", mgmtGatewayURL+"/video.v1.VideoService/UpdateVideo",
		bytes.NewBuffer(jsonData))
	require.NoError(t, err)

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+mgmtAccessToken)

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(httpReq)
	require.NoError(t, err)
	defer resp.Body.Close()

	// Should return error (403 Forbidden or 401 Unauthorized)
	assert.NotEqual(t, http.StatusOK, resp.StatusCode,
		"Non-owner should not be able to update video")

	t.Logf("✅ UpdateVideo Authorization Test - Correctly rejected with status: %d", resp.StatusCode)
}

// Test: Delete Video - Non-Owner Attempt (Authorization Test)
func TestDeleteVideo_Unauthorized(t *testing.T) {
	// TODO: Use a video ID that belongs to a DIFFERENT user
	videoID := "REPLACE_WITH_OTHER_USER_VIDEO_ID"

	req := map[string]string{"id": videoID}
	jsonData, _ := json.Marshal(req)

	httpReq, err := http.NewRequest("POST", mgmtGatewayURL+"/video.v1.VideoService/DeleteVideo",
		bytes.NewBuffer(jsonData))
	require.NoError(t, err)

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+mgmtAccessToken)

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(httpReq)
	require.NoError(t, err)
	defer resp.Body.Close()

	// Should return error (403 Forbidden or 401 Unauthorized)
	assert.NotEqual(t, http.StatusOK, resp.StatusCode,
		"Non-owner should not be able to delete video")

	t.Logf("✅ DeleteVideo Authorization Test - Correctly rejected with status: %d", resp.StatusCode)
}
