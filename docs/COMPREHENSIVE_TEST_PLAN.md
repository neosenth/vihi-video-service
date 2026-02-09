# VIHI Platform - Comprehensive API Test Plan

## Overview
This document outlines detailed test scenarios for all APIs in the VIHI platform, organized by functional area with expected outcomes, edge cases, and validation criteria.

---

## 📋 Test Execution Setup

### Prerequisites
- ✅ All services running (Gateway, User Service, Video Service)
- ✅ Infrastructure running (PostgreSQL, Redis, Kafka, MinIO/R2)
- ✅ Postman or similar API testing tool configured
- ✅ Sample video files prepared (various sizes and formats)
- ✅ Test logging enabled (monitor service logs)

### Environment Variables
```bash
GATEWAY_URL=http://localhost:8000
USER_SERVICE_URL=http://localhost:8001
VIDEO_SERVICE_URL=http://localhost:8002
```

---

## 🧪 Test Categories

### 1. User Management Tests
### 2. Authentication & Authorization Tests
### 3. Video Upload Workflow Tests
### 4. Video Discovery & Search Tests
### 5. Video Engagement Tests
### 6. Video Management Tests
### 7. Performance & Load Tests
### 8. Security & Validation Tests
### 9. Error Handling Tests
### 10. Integration Tests

---

# 1. USER MANAGEMENT TESTS

## Test 1.1: Create User - Happy Path
**Priority:** Critical
**Category:** Functional

### Scenario
Create a new user with valid credentials.

### Test Steps
1. Send POST request to `/user.v1.UserService/CreateUser`
2. Use unique username and email
3. Provide valid password (min 8 characters)

### Request
```json
{
  "username": "testuser001",
  "email": "testuser001@example.com",
  "password": "SecurePass123!"
}
```

### Expected Response
- Status: Success
- Response includes:
  - `user.id` (UUID format)
  - `user.username` matches request
  - `user.email` matches request
  - `user.authProvider` = "AUTH_PROVIDER_LOCAL"
  - `user.hasPassword` = true
  - `user.canChangeUsername` = true
  - `user.role` = "USER_ROLE_USER"
  - `createdAt` and `updatedAt` timestamps present

### Validation Checks
- ✅ User ID is valid UUID
- ✅ Username is exactly as provided
- ✅ Email is exactly as provided
- ✅ Password is NOT in response
- ✅ Default role is USER
- ✅ Timestamps are valid Unix timestamps

### Success Criteria
- User created successfully
- User can authenticate with provided credentials
- User appears in database

---

## Test 1.2: Create User - Duplicate Username
**Priority:** High
**Category:** Validation

### Scenario
Attempt to create user with existing username.

### Test Steps
1. Create first user with username "duplicatetest"
2. Attempt to create second user with same username but different email

### Request
```json
{
  "username": "duplicatetest",
  "email": "different@example.com",
  "password": "SecurePass123!"
}
```

### Expected Response
- Status: Error
- Error code: `ALREADY_EXISTS` or `INVALID_ARGUMENT`
- Error message: "username already exists" or similar

### Validation Checks
- ✅ Second user NOT created
- ✅ Appropriate error message returned
- ✅ First user remains unaffected

---

## Test 1.3: Create User - Duplicate Email
**Priority:** High
**Category:** Validation

### Scenario
Attempt to create user with existing email.

### Test Steps
1. Create first user with email "duplicate@test.com"
2. Attempt to create second user with different username but same email

### Request
```json
{
  "username": "differentuser",
  "email": "duplicate@test.com",
  "password": "SecurePass123!"
}
```

### Expected Response
- Status: Error
- Error code: `ALREADY_EXISTS`
- Error message: "email already exists"

---

## Test 1.4: Create User - Invalid Email Format
**Priority:** Medium
**Category:** Validation

### Scenario
Test email validation with various invalid formats.

### Test Cases
| Email | Expected Result |
|-------|----------------|
| `notanemail` | Rejected |
| `missing@domain` | Rejected |
| `@nodomain.com` | Rejected |
| `spaces in@email.com` | Rejected |
| `valid@domain.com` | Accepted |

---

## Test 1.5: Create User - Weak Password
**Priority:** Medium
**Category:** Security

### Scenario
Test password strength requirements.

### Test Cases
| Password | Expected Result | Reason |
|----------|----------------|---------|
| `short` | Rejected | Too short |
| `12345678` | Depends on policy | Weak |
| `password` | Depends on policy | Common word |
| `SecurePass123!` | Accepted | Strong |

---

## Test 1.6: Get User Profile
**Priority:** High
**Category:** Functional

### Scenario
Retrieve authenticated user's profile.

### Test Steps
1. Authenticate user
2. Call GetUserProfile with user's token/ID

### Request
```json
{
  "userId": "{{USER_ID}}"
}
```

### Headers
```
X-User-ID: {{USER_ID}}
```

### Expected Response
```json
{
  "user": {
    "id": "uuid",
    "username": "testuser001",
    "email": "testuser001@example.com",
    "authProvider": "AUTH_PROVIDER_LOCAL",
    "role": "USER_ROLE_USER",
    "createdAt": "timestamp",
    "updatedAt": "timestamp"
  }
}
```

---

## Test 1.7: Update User Profile
**Priority:** Medium
**Category:** Functional

### Scenario
Update user's bio, display name, etc.

### Test Steps
1. Authenticate user
2. Update profile fields
3. Verify changes persisted

### Request
```json
{
  "bio": "This is my updated bio!",
  "displayName": "Test User Updated"
}
```

### Expected Response
- Updated fields reflected in response
- Other fields remain unchanged
- `updatedAt` timestamp changed

---

# 2. AUTHENTICATION & AUTHORIZATION TESTS

## Test 2.1: Authenticate - Valid Credentials
**Priority:** Critical
**Category:** Security

### Scenario
User logs in with correct email/password.

### Request
```json
{
  "email": "testuser001@example.com",
  "password": "SecurePass123!"
}
```

### Expected Response
```json
{
  "user": {
    "id": "uuid",
    "username": "testuser001",
    "email": "testuser001@example.com"
  },
  "accessToken": "eyJhbGc...",
  "refreshToken": "refresh-token-string",
  "expiresAt": 1234567890
}
```

### Validation Checks
- ✅ `accessToken` is valid JWT
- ✅ `refreshToken` is present
- ✅ `expiresAt` is future timestamp
- ✅ Token can be used for authenticated requests

---

## Test 2.2: Authenticate - Invalid Password
**Priority:** High
**Category:** Security

### Scenario
User provides wrong password.

### Request
```json
{
  "email": "testuser001@example.com",
  "password": "WrongPassword123"
}
```

### Expected Response
- Status: Error
- Error code: `UNAUTHENTICATED`
- Error message: "invalid credentials"
- NO user information returned
- NO token returned

### Security Checks
- ✅ No information leaked about user existence
- ✅ No timing attacks possible
- ✅ Failed attempt logged

---

## Test 2.3: Authenticate - Non-existent User
**Priority:** High
**Category:** Security

### Scenario
Attempt login with email not in system.

### Request
```json
{
  "email": "nonexistent@example.com",
  "password": "AnyPassword123"
}
```

### Expected Response
- Status: Error
- Error code: `UNAUTHENTICATED`
- Error message: "invalid credentials"
- Response identical to invalid password case

---

## Test 2.4: Token Validation
**Priority:** Critical
**Category:** Security

### Scenario
Validate that access tokens work correctly.

### Test Steps
1. Authenticate and receive token
2. Make authenticated request with token
3. Verify request succeeds

### Request
Any authenticated endpoint with header:
```
X-User-ID: {{USER_ID}}
```

### Expected Result
- Request succeeds
- User context available in backend

---

## Test 2.5: Expired Token Handling
**Priority:** High
**Category:** Security

### Scenario
Test behavior with expired access token.

### Test Steps
1. Use expired token in request
2. Verify proper error returned

### Expected Response
- Status: Error
- Error code: `UNAUTHENTICATED`
- Error message: "token expired"

---

## Test 2.6: Refresh Token Flow
**Priority:** High
**Category:** Security

### Scenario
Exchange refresh token for new access token.

### Request
```json
{
  "refreshToken": "{{REFRESH_TOKEN}}"
}
```

### Expected Response
```json
{
  "accessToken": "new-jwt-token",
  "expiresAt": 1234567890
}
```

---

# 3. VIDEO UPLOAD WORKFLOW TESTS

## Test 3.1: Complete Upload Flow - Happy Path
**Priority:** Critical
**Category:** End-to-End

### Scenario
Full video upload workflow from initiation to confirmation.

### Test Steps

#### Step 1: Initiate Upload
**Request:**
```json
{
  "filename": "test-video.mp4",
  "file_size": 5242880,
  "content_type": "video/mp4",
  "description": "Test video upload",
  "visibility": "VIDEO_VISIBILITY_PUBLIC",
  "hashtags": ["test", "demo"],
  "mentions": []
}
```

**Headers:**
```
X-User-ID: {{USER_ID}}
```

**Expected Response:**
```json
{
  "videoId": "uuid",
  "uploadUrl": "https://...r2.cloudflarestorage.com/...",
  "headers": {
    "Content-Type": "video/mp4"
  },
  "expiresAt": "timestamp",
  "isMultipart": false
}
```

**Validations:**
- ✅ `videoId` is valid UUID
- ✅ `uploadUrl` is valid HTTPS URL
- ✅ `uploadUrl` contains R2 domain
- ✅ `expiresAt` is 15 minutes in future
- ✅ `isMultipart` = false for files < 100MB

#### Step 2: Upload to R2
**Method:** PUT
**URL:** `{{uploadUrl}}` from Step 1
**Headers:**
```
Content-Type: video/mp4
```
**Body:** Binary video file

**Expected Response:**
- HTTP Status: 200 OK
- Header `ETag` present
- Response body empty

**Validations:**
- ✅ Status code = 200
- ✅ ETag header present
- ✅ No errors in response

#### Step 3: Confirm Upload
**Request:**
```json
{
  "videoId": "{{VIDEO_ID}}",
  "etag": "{{ETAG_FROM_STEP_2}}"
}
```

**Headers:**
```
X-User-ID: {{USER_ID}}
```

**Expected Response:**
```json
{
  "video": {
    "id": "uuid",
    "userId": "uuid",
    "description": "Test video upload",
    "status": "VIDEO_STATUS_PROCESSING",
    "visibility": "VIDEO_VISIBILITY_PUBLIC",
    "hashtags": ["test", "demo"],
    "createdAt": "timestamp"
  },
  "processingJobId": "kafka-job-id"
}
```

**Validations:**
- ✅ Video ID matches Step 1
- ✅ Status = PROCESSING
- ✅ Description matches request
- ✅ Hashtags match request
- ✅ Processing job ID returned

#### Step 4: Poll for Processing Completion
**Request:**
```json
{
  "id": "{{VIDEO_ID}}"
}
```

**Headers:**
```
X-User-ID: {{USER_ID}}
```

**Repeat every 5 seconds until status changes**

**Expected Final Response:**
```json
{
  "video": {
    "id": "uuid",
    "status": "VIDEO_STATUS_READY",
    "videoUrl": "https://pub-...r2.dev/videos/...",
    "thumbnailUrl": "https://pub-...r2.dev/videos/{userId}/{videoId}/thumbnail/default.jpg"
  }
}
```

---

## Test 3.2: Initiate Upload - Large File (Multipart)
**Priority:** High
**Category:** Functional

### Scenario
Upload file > 100MB requiring multipart upload.

### Request
```json
{
  "filename": "large-video.mp4",
  "file_size": 209715200,
  "content_type": "video/mp4",
  "description": "Large video test",
  "visibility": "VIDEO_VISIBILITY_PUBLIC"
}
```

### Expected Response
```json
{
  "videoId": "uuid",
  "uploadId": "multipart-upload-id",
  "urls": [
    "https://...?partNumber=1",
    "https://...?partNumber=2"
  ],
  "isMultipart": true
}
```

### Validations
- ✅ `isMultipart` = true
- ✅ Multiple URLs returned
- ✅ `uploadId` present for completing multipart upload

---

## Test 3.3: Initiate Upload - Invalid File Type
**Priority:** Medium
**Category:** Validation

### Scenario
Attempt upload with unsupported file type.

### Test Cases
| Content Type | Expected Result |
|--------------|----------------|
| `video/mp4` | Accepted |
| `video/quicktime` | Accepted |
| `video/webm` | Accepted |
| `application/pdf` | Rejected |
| `image/jpeg` | Rejected |
| `text/plain` | Rejected |

---

## Test 3.4: Initiate Upload - File Too Large
**Priority:** Medium
**Category:** Validation

### Scenario
Attempt upload exceeding MAX_VIDEO_SIZE (500MB).

### Request
```json
{
  "filename": "huge-video.mp4",
  "file_size": 524288001,
  "content_type": "video/mp4"
}
```

### Expected Response
- Status: Error
- Error code: `INVALID_ARGUMENT`
- Error message: "file size exceeds maximum"

---

## Test 3.5: Confirm Upload - Invalid ETag
**Priority:** Medium
**Category:** Error Handling

### Scenario
Confirm upload with wrong/missing ETag.

### Request
```json
{
  "videoId": "{{VIDEO_ID}}",
  "etag": "invalid-etag-value"
}
```

### Expected Response
- Status: Error
- Error code: `INVALID_ARGUMENT`
- Error message indicates ETag mismatch

---

## Test 3.6: Confirm Upload - Expired Video ID
**Priority:** Medium
**Category:** Error Handling

### Scenario
Attempt to confirm upload after presigned URL expired.

### Test Steps
1. Initiate upload
2. Wait 16+ minutes (beyond expiry)
3. Attempt to upload to R2
4. Verify upload fails with 403

---

## Test 3.7: Upload Without Authentication
**Priority:** High
**Category:** Security

### Scenario
Attempt upload without X-User-ID header.

### Request
No `X-User-ID` header

### Expected Response
- Status: Error
- Error code: `UNAUTHENTICATED`
- Error message: "authentication required"

---

# 4. VIDEO DISCOVERY & SEARCH TESTS

## Test 4.1: Get Video - Public Video
**Priority:** High
**Category:** Functional

### Scenario
Retrieve public video details.

### Request
```json
{
  "id": "{{PUBLIC_VIDEO_ID}}"
}
```

### Expected Response
```json
{
  "video": {
    "id": "uuid",
    "userId": "uuid",
    "description": "Video description",
    "status": "VIDEO_STATUS_READY",
    "visibility": "VIDEO_VISIBILITY_PUBLIC",
    "thumbnailUrl": "https://...",
    "videoUrl": "https://...",
    "hashtags": ["tag1", "tag2"],
    "viewCount": "123",
    "likeCount": "45",
    "commentCount": "12",
    "shareCount": "6",
    "creator": {
      "id": "uuid",
      "username": "creator_username",
      "profilePictureUrl": "https://..."
    },
    "createdAt": "timestamp"
  }
}
```

### Validations
- ✅ All metadata present
- ✅ Creator info populated
- ✅ URLs are accessible
- ✅ Engagement metrics are numbers

---

## Test 4.2: Get Video - Private Video (Owner)
**Priority:** High
**Category:** Authorization

### Scenario
Owner retrieves their own private video.

### Request
```json
{
  "id": "{{PRIVATE_VIDEO_ID}}"
}
```

### Headers
```
X-User-ID: {{OWNER_USER_ID}}
```

### Expected Response
- Video details returned successfully
- All fields accessible

---

## Test 4.3: Get Video - Private Video (Non-Owner)
**Priority:** High
**Category:** Authorization

### Scenario
Non-owner attempts to view private video.

### Request
```json
{
  "id": "{{PRIVATE_VIDEO_ID}}"
}
```

### Headers
```
X-User-ID: {{DIFFERENT_USER_ID}}
```

### Expected Response
- Status: Error
- Error code: `PERMISSION_DENIED`
- Error message: "video is private"

---

## Test 4.4: Get Video - Non-existent ID
**Priority:** Medium
**Category:** Error Handling

### Scenario
Request video with invalid/non-existent ID.

### Request
```json
{
  "id": "00000000-0000-0000-0000-000000000000"
}
```

### Expected Response
- Status: Error
- Error code: `NOT_FOUND`
- Error message: "video not found"

---

## Test 4.5: Get User Videos - With Pagination
**Priority:** High
**Category:** Functional

### Scenario
List user's videos with pagination.

### Request
```json
{
  "userId": "{{USER_ID}}",
  "pagination": {
    "page": 1,
    "pageSize": 10
  }
}
```

### Expected Response
```json
{
  "videos": [
    {
      "id": "uuid",
      "description": "...",
      "thumbnailUrl": "...",
      "status": "VIDEO_STATUS_READY",
      "viewCount": "100"
    }
  ],
  "pagination": {
    "page": 1,
    "pageSize": 10,
    "totalPages": 3,
    "totalItems": 25,
    "hasNext": true,
    "hasPrevious": false
  }
}
```

### Validations
- ✅ Videos array ≤ pageSize
- ✅ Pagination metadata correct
- ✅ `hasNext` = true if more pages exist
- ✅ `hasPrevious` = false on page 1

---

## Test 4.6: Get User Videos - Page 2
**Priority:** Medium
**Category:** Functional

### Scenario
Request second page of results.

### Request
```json
{
  "userId": "{{USER_ID}}",
  "pagination": {
    "page": 2,
    "pageSize": 10
  }
}
```

### Validations
- ✅ Different videos than page 1
- ✅ `hasPrevious` = true
- ✅ Correct page number in response

---

## Test 4.7: Get Videos By Hashtag
**Priority:** High
**Category:** Functional

### Scenario
Search videos by hashtag.

### Request
```json
{
  "hashtag": "travel",
  "pagination": {
    "page": 1,
    "pageSize": 20
  }
}
```

### Expected Response
```json
{
  "videos": [
    {
      "id": "uuid",
      "description": "...",
      "hashtags": ["travel", "..."],
      "thumbnailUrl": "..."
    }
  ],
  "pagination": {...}
}
```

### Validations
- ✅ All returned videos contain "travel" hashtag
- ✅ Only public/accessible videos returned
- ✅ Sorted by relevance/recency

---

## Test 4.8: Get Videos By Hashtag - Case Insensitive
**Priority:** Medium
**Category:** Functional

### Scenario
Verify hashtag search is case-insensitive.

### Test Steps
1. Search for `#Travel`
2. Search for `#travel`
3. Search for `#TRAVEL`

### Expected Result
All three searches return same results

---

## Test 4.9: Get Trending Sounds
**Priority:** Medium
**Category:** Functional

### Scenario
Retrieve most popular audio tracks.

### Request
```json
{
  "limit": 10
}
```

### Expected Response
```json
{
  "sounds": [
    {
      "id": "uuid",
      "title": "Sound name",
      "artist": "Artist name",
      "duration": 30,
      "useCount": "1234",
      "thumbnailUrl": "..."
    }
  ]
}
```

### Validations
- ✅ Sounds ordered by useCount DESC
- ✅ Max `limit` sounds returned
- ✅ All required fields present

---

## Test 4.10: Get Playback URLs
**Priority:** Critical
**Category:** Functional

### Scenario
Get all video quality variants and HLS playlist.

### Request
```json
{
  "videoId": "{{VIDEO_ID}}"
}
```

### Expected Response
```json
{
  "videoId": "uuid",
  "qualities": [
    {
      "quality": "1080p",
      "url": "https://...1080p/video.mp4",
      "width": 1920,
      "height": 1080,
      "bitrate": "5000000",
      "fileSize": "15728640"
    },
    {
      "quality": "720p",
      "url": "https://...720p/video.mp4",
      "width": 1280,
      "height": 720,
      "bitrate": "2500000",
      "fileSize": "7864320"
    },
    {
      "quality": "480p",
      "url": "https://...480p/video.mp4",
      "width": 854,
      "height": 480,
      "bitrate": "1000000",
      "fileSize": "3145728"
    }
  ],
  "hlsUrl": "https://.../playlist.m3u8",
  "thumbnailUrl": "https://.../thumbnail.jpg",
  "previewUrl": "https://.../preview.gif"
}
```

### Validations
- ✅ Multiple quality options available
- ✅ HLS playlist URL present
- ✅ All URLs accessible
- ✅ Qualities sorted DESC by resolution

---

# 5. VIDEO ENGAGEMENT TESTS

## Test 5.1: Increment View Count - First View
**Priority:** High
**Category:** Functional

### Scenario
User views video for first time.

### Request
```json
{
  "videoId": "{{VIDEO_ID}}",
  "viewerId": "{{USER_ID}}"
}
```

### Expected Response
```json
{
  "viewCount": "1"
}
```

### Validations
- ✅ View count incremented by 1
- ✅ Duplicate views within timeframe ignored

---

## Test 5.2: Increment View Count - Duplicate View
**Priority:** Medium
**Category:** Functional

### Scenario
Same user views same video again quickly.

### Test Steps
1. Record view for user A on video X
2. Immediately record another view for same user/video

### Expected Result
- View count NOT incremented second time
- Or minimal increment if de-duplication window passed

---

## Test 5.3: Increment View Count - Anonymous Viewer
**Priority:** Medium
**Category:** Functional

### Scenario
Anonymous user (no authentication) views video.

### Request
```json
{
  "videoId": "{{VIDEO_ID}}"
}
```
(No viewerId provided)

### Expected Result
- View count incremented
- Tracking via IP or session

---

# 6. VIDEO MANAGEMENT TESTS

## Test 6.1: Update Video - Description
**Priority:** High
**Category:** Functional

### Scenario
Video owner updates description.

### Request
```json
{
  "id": "{{VIDEO_ID}}",
  "description": "Updated description text"
}
```

### Headers
```
X-User-ID: {{OWNER_USER_ID}}
```

### Expected Response
```json
{
  "video": {
    "id": "uuid",
    "description": "Updated description text",
    "updatedAt": "new_timestamp"
  }
}
```

### Validations
- ✅ Description updated
- ✅ `updatedAt` timestamp changed
- ✅ Other fields unchanged

---

## Test 6.2: Update Video - Change Visibility
**Priority:** High
**Category:** Functional

### Scenario
Change video from public to private.

### Request
```json
{
  "id": "{{VIDEO_ID}}",
  "visibility": "VIDEO_VISIBILITY_PRIVATE"
}
```

### Expected Response
- Video visibility updated
- Video no longer appears in public feeds

### Validation
- ✅ Non-owner cannot access video
- ✅ Owner can still access

---

## Test 6.3: Update Video - Add/Remove Hashtags
**Priority:** Medium
**Category:** Functional

### Scenario
Modify video hashtags.

### Request
```json
{
  "id": "{{VIDEO_ID}}",
  "hashtags": ["newtag1", "newtag2", "updated"]
}
```

### Expected Response
- Hashtags completely replaced (not merged)
- Video appears in searches for new hashtags
- Video no longer in searches for removed hashtags

---

## Test 6.4: Update Video - Non-Owner Attempt
**Priority:** High
**Category:** Authorization

### Scenario
Non-owner tries to update video.

### Request
```json
{
  "id": "{{VIDEO_ID}}",
  "description": "Hacked!"
}
```

### Headers
```
X-User-ID: {{DIFFERENT_USER_ID}}
```

### Expected Response
- Status: Error
- Error code: `PERMISSION_DENIED`
- Error message: "not authorized to update video"

---

## Test 6.5: Delete Video - Soft Delete
**Priority:** High
**Category:** Functional

### Scenario
Video owner deletes their video.

### Request
```json
{
  "id": "{{VIDEO_ID}}"
}
```

### Headers
```
X-User-ID: {{OWNER_USER_ID}}
```

### Expected Response
```json
{
  "success": true
}
```

### Validations
- ✅ Video no longer appears in searches
- ✅ Direct access returns NOT_FOUND
- ✅ Database record marked as deleted (not physically removed)
- ✅ R2 files may remain for recovery

---

## Test 6.6: Delete Video - Non-Owner Attempt
**Priority:** High
**Category:** Security

### Scenario
Non-owner attempts to delete video.

### Request
```json
{
  "id": "{{VIDEO_ID}}"
}
```

### Headers
```
X-User-ID: {{DIFFERENT_USER_ID}}
```

### Expected Response
- Status: Error
- Error code: `PERMISSION_DENIED`
- Video remains intact

---

# 7. PERFORMANCE & LOAD TESTS

## Test 7.1: Concurrent Uploads
**Priority:** Medium
**Category:** Performance

### Scenario
Multiple users uploading simultaneously.

### Test Steps
1. Initiate 10 uploads concurrently
2. Upload all files to R2 in parallel
3. Confirm all uploads

### Success Criteria
- ✅ All uploads succeed
- ✅ No race conditions
- ✅ Response times < 500ms for initiate
- ✅ No database deadlocks

---

## Test 7.2: High Volume Video Retrieval
**Priority:** Medium
**Category:** Performance

### Scenario
Many concurrent users viewing videos.

### Test Steps
1. Send 100 GetVideo requests simultaneously
2. Measure response times

### Success Criteria
- ✅ All requests succeed
- ✅ Average response time < 200ms
- ✅ 95th percentile < 500ms
- ✅ No timeout errors

---

## Test 7.3: Pagination Performance
**Priority:** Low
**Category:** Performance

### Scenario
Test performance with large datasets.

### Test Steps
1. Create 1000 videos
2. Request page 50 with pageSize=20

### Success Criteria
- ✅ Response time < 300ms
- ✅ Correct offset calculation
- ✅ Efficient SQL queries (LIMIT/OFFSET)

---

# 8. SECURITY & VALIDATION TESTS

## Test 8.1: SQL Injection Attempts
**Priority:** Critical
**Category:** Security

### Scenario
Attempt SQL injection in various fields.

### Test Cases
```json
{
  "description": "'; DROP TABLE videos; --",
  "hashtag": "test' OR '1'='1",
  "username": "admin' --"
}
```

### Expected Result
- All malicious input safely escaped
- No SQL execution
- Data stored as plain text

---

## Test 8.2: XSS Prevention
**Priority:** High
**Category:** Security

### Scenario
Test XSS in user-generated content.

### Test Cases
```json
{
  "description": "<script>alert('XSS')</script>",
  "bio": "<img src=x onerror=alert(1)>"
}
```

### Expected Result
- Scripts not executed when rendered
- Content sanitized or encoded

---

## Test 8.3: File Upload Exploits
**Priority:** Critical
**Category:** Security

### Scenario
Attempt to upload malicious files disguised as videos.

### Test Cases
- PHP file with .mp4 extension
- Executable with video MIME type
- File with embedded malicious metadata

### Expected Result
- Files rejected or quarantined
- Content-type validation strict
- File signature verification

---

## Test 8.4: Rate Limiting
**Priority:** High
**Category:** Security

### Scenario
Test rate limits on sensitive endpoints.

### Test Steps
1. Send 100 CreateUser requests rapidly
2. Verify rate limit triggered

### Expected Response (after limit)
- Status: Error
- Error code: `RESOURCE_EXHAUSTED`
- Error message: "rate limit exceeded"
- Retry-After header present

---

# 9. ERROR HANDLING TESTS

## Test 9.1: Database Connection Failure
**Priority:** High
**Category:** Resilience

### Scenario
Database becomes unavailable during request.

### Test Steps
1. Stop PostgreSQL container
2. Make API request
3. Restart PostgreSQL

### Expected Response
- Status: Error
- Error code: `UNAVAILABLE`
- Error message: "service temporarily unavailable"
- Graceful degradation

---

## Test 9.2: Redis Connection Failure
**Priority:** Medium
**Category:** Resilience

### Scenario
Redis cache unavailable.

### Test Steps
1. Stop Redis container
2. Make cached request

### Expected Response
- Request succeeds (falls back to DB)
- Performance degraded but functional
- Error logged but not exposed to client

---

## Test 9.3: Kafka Unavailable
**Priority:** Medium
**Category:** Resilience

### Scenario
Kafka down during video upload.

### Test Steps
1. Stop Kafka
2. Confirm video upload

### Expected Response
- Upload accepted
- Processing queued locally or retried
- User notified of delayed processing

---

## Test 9.4: R2 Upload Failure
**Priority:** High
**Category:** Error Handling

### Scenario
R2 upload fails (network error, quota exceeded).

### Test Steps
1. Use invalid R2 credentials
2. Attempt upload

### Expected Response
- Client receives upload error
- Video marked as failed
- User can retry

---

# 10. INTEGRATION TESTS

## Test 10.1: Full User Journey
**Priority:** Critical
**Category:** End-to-End

### Scenario
Complete user lifecycle from registration to video viewing.

### Steps
1. Register new user
2. Authenticate
3. Upload video
4. View own video
5. Update video metadata
6. Search for video by hashtag
7. View engagement metrics
8. Delete video

### Success Criteria
- ✅ All steps complete without errors
- ✅ Data consistency maintained
- ✅ Proper authorization at each step

---

## Test 10.2: Multi-User Interaction
**Priority:** High
**Category:** Integration

### Scenario
Two users interacting with same video.

### Steps
1. User A uploads video
2. User B views video (increment view)
3. User B searches and finds video
4. User A updates video
5. User B sees updated content

### Success Criteria
- ✅ View count accurate
- ✅ Updates reflected for all users
- ✅ No race conditions

---

## Test 10.3: Video Processing Pipeline
**Priority:** Critical
**Category:** Integration

### Scenario
End-to-end video processing workflow.

### Steps
1. Upload source video
2. Kafka message published
3. Processing service consumes message
4. Video transcoded to multiple qualities
5. Thumbnails generated
6. HLS playlist created
7. Video status updated to READY
8. Playback URLs accessible

### Success Criteria
- ✅ All processing steps complete
- ✅ Status updates correct
- ✅ All quality variants playable
- ✅ Processing time reasonable

---

# 📊 TEST EXECUTION TRACKING

## Test Results Template

| Test ID | Test Name | Status | Date | Tester | Notes |
|---------|-----------|--------|------|--------|-------|
| 1.1 | Create User - Happy Path | ⬜ | | | |
| 1.2 | Create User - Duplicate Username | ⬜ | | | |
| 1.3 | Create User - Duplicate Email | ⬜ | | | |
| ... | ... | ... | ... | ... | ... |

**Status Legend:**
- ✅ Passed
- ❌ Failed
- ⚠️ Partial/Warning
- ⬜ Not Tested
- 🔄 In Progress

---

# 🐛 BUG REPORTING TEMPLATE

```markdown
## Bug Report: [Short Title]

**Test ID:** [e.g., 3.1]
**Priority:** [Critical/High/Medium/Low]
**Environment:** [Gateway v1.0, Video Service v1.0]

### Description
[Clear description of the issue]

### Steps to Reproduce
1. [First step]
2. [Second step]
3. [Result]

### Expected Behavior
[What should happen]

### Actual Behavior
[What actually happened]

### Request/Response
```json
// Request
{...}

// Response
{...}
```

### Logs
```
[Service logs if applicable]
```

### Impact
[How this affects users/system]

### Proposed Fix
[If known]
```

---

# ✅ TEST COMPLETION CRITERIA

## Phase 1: Critical Path (Must Pass)
- [ ] User registration and authentication
- [ ] Complete video upload workflow
- [ ] Video retrieval and playback
- [ ] Authorization checks working

## Phase 2: Core Features (Should Pass)
- [ ] Video search and discovery
- [ ] User profile management
- [ ] Video updates and deletion
- [ ] Engagement metrics

## Phase 3: Edge Cases (Nice to Have)
- [ ] Error handling scenarios
- [ ] Performance under load
- [ ] Security validations

## Phase 4: Production Readiness
- [ ] All security tests passed
- [ ] Load testing completed
- [ ] Monitoring and logging verified
- [ ] Documentation complete

---

# 📝 NOTES & OBSERVATIONS

**Test Environment:**
- Gateway: http://localhost:8000
- User Service: http://localhost:8001
- Video Service: http://localhost:8002

**Infrastructure:**
- PostgreSQL: localhost:5432
- Redis: localhost:6379
- Kafka: localhost:9092
- Cloudflare R2: certainity bucket

**Test Data:**
- Sample videos: `/test-data/videos/`
- Test user credentials: See test_users.json

---

**Document Version:** 1.0
**Last Updated:** 2026-01-10
**Maintained By:** QA Team
