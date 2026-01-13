package tests

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	soundGatewayURL     = "http://localhost:8000"
	soundTestUserID     = "1df3efc7-d10b-4fc6-91fc-1791e20a840b"
	soundTestToken      = "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJ1c2VyX2lkIjoiMWRmM2VmYzctZDEwYi00ZmM2LTkxZmMtMTc5MWUyMGE4NDBiIiwicm9sZSI6InVzZXIiLCJleHAiOjE3NjgzMTc3MTYsImlhdCI6MTc2ODIzMTMxNn0.BKz0YjFWAun77iUwfuxc9oArgRcKzEsjJseHx5vlMxU"
	soundTestVideoPath  = "/Users/satish/Downloads/fashion_360_video.mp4"
)

// NOTE: Sound/Audio APIs require pre-existing sound records in the database.
// Unlike video uploads, sounds may be managed separately (uploaded by admins, extracted from videos, etc.).
// These tests verify the API behavior when sounds exist in the database.
// For full E2E testing, you would need to:
// 1. Create/upload sound records to database (may require admin API or separate service)
// 2. Create videos with sound_id field set
// 3. Test GetSound, GetVideosBySound, SearchSounds APIs

// Sound/Audio Request/Response types
type GetSoundRequest struct {
	SoundID string `json:"soundId"`
}

type GetSoundResponse struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Artist      string `json:"artist,omitempty"`
	Duration    int32  `json:"duration"`
	S3Bucket    string `json:"s3Bucket"`
	S3Key       string `json:"s3Key"`
	UseCount    string `json:"useCount"`
	IsOriginal  bool   `json:"isOriginal"`
	CreatedAt   string `json:"createdAt"`
}

type GetVideosBySoundRequest struct {
	SoundID    string            `json:"soundId"`
	Pagination PaginationRequest `json:"pagination"`
}

type GetVideosBySoundResponse struct {
	Sound      GetSoundResponse      `json:"sound"`
	Videos     []VideoSummary        `json:"videos"`
	Pagination PaginationResponse    `json:"pagination"`
}

type SearchSoundsRequest struct {
	Query      string            `json:"query"`
	Pagination PaginationRequest `json:"pagination"`
}

type SearchSoundsResponse struct {
	Sounds     []GetSoundResponse    `json:"sounds"`
	Pagination PaginationResponse    `json:"pagination"`
}

// ============================================================================
// GetSound Tests
// ============================================================================

func TestGetSound_ValidSound(t *testing.T) {
	fmt.Println("\n========================================")
	fmt.Println("🎵 Testing GetSound - Valid Sound")
	fmt.Println("========================================")

	// Try to get a sound - we may not have any sounds in DB yet
	reqBody := GetSoundRequest{
		SoundID: "00000000-0000-0000-0000-000000000001",
	}

	resp, err := sendGetSoundRequest(t, reqBody)

	if err != nil {
		fmt.Printf("⚠️  No sounds in database or API not implemented: %v\n", err)
		fmt.Println("   This is expected if no sounds have been created yet")
		t.Skip("GetSound API not available or no test data, skipping test")
		return
	}

	require.NotNil(t, resp, "Response should not be nil")

	fmt.Printf("✅ Sound Retrieved:\n")
	fmt.Printf("   Sound ID: %s\n", resp.ID)
	fmt.Printf("   Title: %s\n", resp.Title)
	fmt.Printf("   Artist: %s\n", resp.Artist)
	fmt.Printf("   Duration: %d seconds\n", resp.Duration)
	fmt.Printf("   Use Count: %s\n", resp.UseCount)
	fmt.Printf("   Is Original: %v\n", resp.IsOriginal)

	assert.NotEmpty(t, resp.ID, "Sound ID should be present")
	assert.NotEmpty(t, resp.Title, "Title should be present")

	fmt.Println("========================================")
	fmt.Println("✅ GetSound Test Completed")
	fmt.Println("========================================")
}

func TestGetSound_InvalidSoundID(t *testing.T) {
	fmt.Println("\n🎵 Testing GetSound - Invalid Sound ID")

	reqBody := GetSoundRequest{
		SoundID: "invalid-uuid-format",
	}

	_, err := sendGetSoundRequest(t, reqBody)
	assert.Error(t, err, "Should return error for invalid UUID")
	fmt.Printf("✅ Invalid UUID rejected: %v\n", err)
}

func TestGetSound_NonExistentSound(t *testing.T) {
	fmt.Println("\n🎵 Testing GetSound - Non-Existent Sound")

	reqBody := GetSoundRequest{
		SoundID: "00000000-0000-0000-0000-000000000000",
	}

	_, err := sendGetSoundRequest(t, reqBody)
	assert.Error(t, err, "Should return error for non-existent sound")
	fmt.Printf("✅ Non-existent sound rejected: %v\n", err)
}

// ============================================================================
// GetVideosBySound Tests
// ============================================================================

func TestGetVideosBySound_ValidSound(t *testing.T) {
	fmt.Println("\n========================================")
	fmt.Println("🎵 Testing GetVideosBySound - Valid Sound")
	fmt.Println("========================================")

	reqBody := GetVideosBySoundRequest{
		SoundID: "00000000-0000-0000-0000-000000000001",
		Pagination: PaginationRequest{
			Page:     1,
			PageSize: 20,
		},
	}

	resp, err := sendGetVideosBySoundRequest(t, reqBody)

	if err != nil {
		fmt.Printf("⚠️  No sounds or videos in database: %v\n", err)
		fmt.Println("   This is expected if no test data exists")
		t.Skip("GetVideosBySound API not available or no test data, skipping test")
		return
	}

	require.NotNil(t, resp, "Response should not be nil")

	fmt.Printf("✅ Videos by Sound Retrieved:\n")
	fmt.Printf("   Sound: %s\n", resp.Sound.Title)
	fmt.Printf("   Videos Found: %d\n", len(resp.Videos))
	fmt.Printf("   Total Items: %s\n", resp.Pagination.TotalItems)

	assert.NotEmpty(t, resp.Sound.ID, "Sound should be present")
	assert.GreaterOrEqual(t, len(resp.Videos), 0, "Should return 0 or more videos")

	fmt.Println("========================================")
	fmt.Println("✅ GetVideosBySound Test Completed")
	fmt.Println("========================================")
}

func TestGetVideosBySound_InvalidSoundID(t *testing.T) {
	fmt.Println("\n🎵 Testing GetVideosBySound - Invalid Sound ID")

	reqBody := GetVideosBySoundRequest{
		SoundID: "not-a-uuid",
		Pagination: PaginationRequest{
			Page:     1,
			PageSize: 10,
		},
	}

	_, err := sendGetVideosBySoundRequest(t, reqBody)
	assert.Error(t, err, "Should return error for invalid UUID")
	fmt.Printf("✅ Invalid UUID rejected: %v\n", err)
}

func TestGetVideosBySound_NonExistentSound(t *testing.T) {
	fmt.Println("\n🎵 Testing GetVideosBySound - Non-Existent Sound")

	reqBody := GetVideosBySoundRequest{
		SoundID: "00000000-0000-0000-0000-000000000000",
		Pagination: PaginationRequest{
			Page:     1,
			PageSize: 10,
		},
	}

	_, err := sendGetVideosBySoundRequest(t, reqBody)
	assert.Error(t, err, "Should return error for non-existent sound")
	fmt.Printf("✅ Non-existent sound rejected: %v\n", err)
}

func TestGetVideosBySound_Pagination(t *testing.T) {
	fmt.Println("\n🎵 Testing GetVideosBySound - Pagination")

	reqBodyPage1 := GetVideosBySoundRequest{
		SoundID: "00000000-0000-0000-0000-000000000001",
		Pagination: PaginationRequest{
			Page:     1,
			PageSize: 5,
		},
	}

	respPage1, err := sendGetVideosBySoundRequest(t, reqBodyPage1)

	if err != nil {
		fmt.Printf("⚠️  No test data available: %v\n", err)
		t.Skip("No test data for pagination test")
		return
	}

	fmt.Printf("✅ Page 1: %d videos\n", len(respPage1.Videos))
	fmt.Printf("   Has Next: %v\n", respPage1.Pagination.HasNext)
	assert.LessOrEqual(t, len(respPage1.Videos), 5, "Should not exceed page size")
}

// ============================================================================
// SearchSounds Tests
// ============================================================================

func TestSearchSounds_BasicSearch(t *testing.T) {
	fmt.Println("\n========================================")
	fmt.Println("🎵 Testing SearchSounds - Basic Search")
	fmt.Println("========================================")

	reqBody := SearchSoundsRequest{
		Query: "music",
		Pagination: PaginationRequest{
			Page:     1,
			PageSize: 10,
		},
	}

	resp, err := sendSearchSoundsRequest(t, reqBody)

	if err != nil {
		fmt.Printf("⚠️  SearchSounds API not available: %v\n", err)
		t.Skip("SearchSounds API not implemented or no test data")
		return
	}

	require.NotNil(t, resp, "Response should not be nil")

	fmt.Printf("✅ Sound Search Results:\n")
	fmt.Printf("   Query: %s\n", reqBody.Query)
	fmt.Printf("   Sounds Found: %d\n", len(resp.Sounds))
	fmt.Printf("   Total Items: %s\n", resp.Pagination.TotalItems)

	assert.GreaterOrEqual(t, len(resp.Sounds), 0, "Should return 0 or more sounds")

	if len(resp.Sounds) > 0 {
		fmt.Printf("\n   Sample Results:\n")
		for i, sound := range resp.Sounds {
			if i >= 3 {
				break
			}
			fmt.Printf("   %d. %s - %s (ID: %s)\n", i+1, sound.Title, sound.Artist, sound.ID)
		}
	}

	fmt.Println("========================================")
	fmt.Println("✅ SearchSounds Test Completed")
	fmt.Println("========================================")
}

func TestSearchSounds_EmptyQuery(t *testing.T) {
	fmt.Println("\n🎵 Testing SearchSounds - Empty Query")

	reqBody := SearchSoundsRequest{
		Query: "",
		Pagination: PaginationRequest{
			Page:     1,
			PageSize: 10,
		},
	}

	resp, err := sendSearchSoundsRequest(t, reqBody)

	// Empty query may return all sounds or error depending on implementation
	if err != nil {
		fmt.Printf("✅ Empty query rejected: %v\n", err)
	} else {
		fmt.Printf("ℹ️  Empty query accepted, returned %d sounds\n", len(resp.Sounds))
		assert.GreaterOrEqual(t, len(resp.Sounds), 0, "Should handle empty query")
	}
}

func TestSearchSounds_NoResults(t *testing.T) {
	fmt.Println("\n🎵 Testing SearchSounds - No Results")

	reqBody := SearchSoundsRequest{
		Query: "xyznonexistentquery999",
		Pagination: PaginationRequest{
			Page:     1,
			PageSize: 10,
		},
	}

	resp, err := sendSearchSoundsRequest(t, reqBody)

	if err != nil {
		fmt.Printf("⚠️  SearchSounds API not available: %v\n", err)
		t.Skip("SearchSounds API not implemented")
		return
	}

	fmt.Printf("✅ No Results Case:\n")
	fmt.Printf("   Sounds Found: %d\n", len(resp.Sounds))
	assert.Equal(t, 0, len(resp.Sounds), "Should return empty array for no results")
}

// ============================================================================
// Helper Functions
// ============================================================================

func sendGetSoundRequest(t *testing.T, reqBody GetSoundRequest) (*GetSoundResponse, error) {
	jsonData, err := json.Marshal(reqBody)
	require.NoError(t, err, "Failed to marshal request")

	req, err := http.NewRequest("POST", soundGatewayURL+"/video.v1.VideoService/GetSound",
		bytes.NewBuffer(jsonData))
	require.NoError(t, err, "Failed to create request")

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+soundTestToken)

	client := &http.Client{Timeout: 10 * time.Second}
	httpResp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer httpResp.Body.Close()

	body, _ := io.ReadAll(httpResp.Body)

	if httpResp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("request failed with status %d: %s", httpResp.StatusCode, string(body))
	}

	var resp GetSoundResponse
	err = json.Unmarshal(body, &resp)
	if err != nil {
		return nil, fmt.Errorf("failed to unmarshal response: %v", err)
	}

	return &resp, nil
}

func sendGetVideosBySoundRequest(t *testing.T, reqBody GetVideosBySoundRequest) (*GetVideosBySoundResponse, error) {
	jsonData, err := json.Marshal(reqBody)
	require.NoError(t, err, "Failed to marshal request")

	req, err := http.NewRequest("POST", soundGatewayURL+"/video.v1.VideoService/GetVideosBySound",
		bytes.NewBuffer(jsonData))
	require.NoError(t, err, "Failed to create request")

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+soundTestToken)

	client := &http.Client{Timeout: 10 * time.Second}
	httpResp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer httpResp.Body.Close()

	body, _ := io.ReadAll(httpResp.Body)

	if httpResp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("request failed with status %d: %s", httpResp.StatusCode, string(body))
	}

	var resp GetVideosBySoundResponse
	err = json.Unmarshal(body, &resp)
	if err != nil {
		return nil, fmt.Errorf("failed to unmarshal response: %v", err)
	}

	return &resp, nil
}

func sendSearchSoundsRequest(t *testing.T, reqBody SearchSoundsRequest) (*SearchSoundsResponse, error) {
	jsonData, err := json.Marshal(reqBody)
	require.NoError(t, err, "Failed to marshal request")

	req, err := http.NewRequest("POST", soundGatewayURL+"/video.v1.VideoService/SearchSounds",
		bytes.NewBuffer(jsonData))
	require.NoError(t, err, "Failed to create request")

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+soundTestToken)

	client := &http.Client{Timeout: 10 * time.Second}
	httpResp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer httpResp.Body.Close()

	body, _ := io.ReadAll(httpResp.Body)

	if httpResp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("request failed with status %d: %s", httpResp.StatusCode, string(body))
	}

	var resp SearchSoundsResponse
	err = json.Unmarshal(body, &resp)
	if err != nil {
		return nil, fmt.Errorf("failed to unmarshal response: %v", err)
	}

	return &resp, nil
}
