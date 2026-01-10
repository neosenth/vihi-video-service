# Video Service Testing Workflow

## Overview
This document provides a streamlined testing workflow for the VIHI Video Service. Use this as a quick reference during development and QA testing.

---

## 🚀 Quick Start Testing Checklist

### Prerequisites
```bash
# 1. Start infrastructure
cd /Users/satish/Desktop/neosenth
docker-compose up -d

# 2. Verify all containers running
docker ps

# 3. Start services
# Terminal 1 - User Service
cd vihi-user-service
set -a && source .env && set +a && ./bin/user-service

# Terminal 2 - Video Service
cd vihi-video-service
set -a && source .env && set +a && ./bin/video-service

# Terminal 3 - Gateway
cd vihi-gateway
set -a && source .env && set +a && ./bin/gateway

# 4. Verify services via reflection
grpcurl -plaintext localhost:8000 list
```

### Monitor Logs
```bash
# Terminal 4 - Watch all service logs
tail -f ../vihi-user-service/nohup.out
tail -f nohup.out
tail -f ../vihi-gateway/nohup.out
```

---

## 📋 Critical Path Testing (Must Test Before Deploy)

### 1. User Setup Flow (5 mins)

#### Create Test User
```bash
# Via Postman gRPC or curl
Service: user.v1.UserService
Method: CreateUser

Request:
{
  "username": "testuser_{{timestamp}}",
  "email": "test{{timestamp}}@example.com",
  "password": "TestPass123!"
}

✅ Save: user.id
```

#### Authenticate User
```bash
Method: Authenticate

Request:
{
  "email": "test{{timestamp}}@example.com",
  "password": "TestPass123!"
}

✅ Save: accessToken, user.id
```

---

### 2. Video Upload Flow (10 mins)

#### Step 1: Initiate Upload
```bash
Service: video.v1.VideoService
Method: InitiateUpload

Headers:
- X-User-ID: {{user_id}}

Request:
{
  "filename": "test-video.mp4",
  "file_size": 5242880,
  "content_type": "video/mp4",
  "description": "Test upload at {{timestamp}}",
  "visibility": "VIDEO_VISIBILITY_PUBLIC",
  "hashtags": ["test", "qa"],
  "mentions": []
}

✅ Save: videoId, uploadUrl

✅ Verify:
- videoId is valid UUID
- uploadUrl contains R2 domain
- expiresAt is ~15 mins in future
- isMultipart = false (for files < 100MB)
```

#### Step 2: Upload to R2
```bash
Method: PUT
URL: {{uploadUrl}} (from Step 1)
Headers:
- Content-Type: video/mp4
Body: Binary video file

✅ Save: ETag from response headers

✅ Verify:
- HTTP 200 OK
- ETag header present
- No error in response body
```

#### Step 3: Confirm Upload
```bash
Method: ConfirmUpload

Headers:
- X-User-ID: {{user_id}}

Request:
{
  "videoId": "{{videoId}}",
  "etag": "{{etag}}"
}

✅ Save: processingJobId

✅ Verify:
- video.status = VIDEO_STATUS_PROCESSING
- processingJobId returned
- video.hashtags match request
```

#### Step 4: Check Processing Status
```bash
Method: GetVideo

Headers:
- X-User-ID: {{user_id}}

Request:
{
  "id": "{{videoId}}"
}

✅ Poll every 5 seconds until:
- status = VIDEO_STATUS_READY
- videoUrl present
- thumbnailUrl present

⚠️ If status stuck in PROCESSING for >60s:
- Check Kafka: docker logs vihi-kafka
- Check video service logs
- Verify processing service running
```

---

### 3. Video Retrieval Flow (3 mins)

#### Get Video Details
```bash
Method: GetVideo

Request:
{
  "id": "{{videoId}}"
}

✅ Verify:
- All metadata present
- creator.username populated
- engagement metrics are numbers
- status = VIDEO_STATUS_READY
```

#### Get Playback URLs
```bash
Method: GetPlaybackURLs

Request:
{
  "videoId": "{{videoId}}"
}

✅ Verify:
- Multiple quality options (1080p, 720p, 480p)
- hlsUrl present
- thumbnailUrl present
- All URLs are HTTPS
- URLs contain R2 public domain
```

#### Test Playback URL
```bash
# Copy one of the quality URLs
# Open in browser or video player
# Verify video plays successfully

✅ Verify:
- Video loads and plays
- No 403/404 errors
- Correct video content
```

---

### 4. Video Discovery Flow (5 mins)

#### Get User's Videos
```bash
Method: GetUserVideos

Headers:
- X-User-ID: {{user_id}}

Request:
{
  "userId": "{{user_id}}",
  "pagination": {
    "page": 1,
    "pageSize": 20
  }
}

✅ Verify:
- Uploaded video appears in list
- Pagination metadata correct
- Videos sorted by createdAt DESC
```

#### Search by Hashtag
```bash
Method: GetVideosByHashtag

Request:
{
  "hashtag": "test",
  "pagination": {
    "page": 1,
    "pageSize": 20
  }
}

✅ Verify:
- Uploaded video found (if public)
- All videos contain "test" hashtag
- Only public videos returned
```

---

### 5. Video Engagement Flow (2 mins)

#### Increment View Count
```bash
Method: IncrementViewCount

Headers:
- X-User-ID: {{user_id}}

Request:
{
  "videoId": "{{videoId}}",
  "viewerId": "{{user_id}}"
}

✅ Verify:
- viewCount incremented
- Subsequent calls don't increment (de-duplication)
```

#### Verify View Count Updated
```bash
Method: GetVideo

Request:
{
  "id": "{{videoId}}"
}

✅ Verify:
- video.viewCount matches expected count
```

---

### 6. Video Management Flow (3 mins)

#### Update Video
```bash
Method: UpdateVideo

Headers:
- X-User-ID: {{user_id}}

Request:
{
  "id": "{{videoId}}",
  "description": "Updated description",
  "visibility": "VIDEO_VISIBILITY_PRIVATE",
  "hashtags": ["updated", "newhashtag"]
}

✅ Verify:
- Description updated
- Visibility changed
- Hashtags replaced (not appended)
- updatedAt timestamp changed
```

#### Verify Update Reflected
```bash
Method: GetVideo

Request:
{
  "id": "{{videoId}}"
}

✅ Verify:
- All updates applied
- Other fields unchanged
```

#### Delete Video
```bash
Method: DeleteVideo

Headers:
- X-User-ID: {{user_id}}

Request:
{
  "id": "{{videoId}}"
}

✅ Verify:
- Response: { "success": true }
```

#### Verify Deletion
```bash
Method: GetVideo

Request:
{
  "id": "{{videoId}}"
}

✅ Verify:
- Error: NOT_FOUND
- Video not in user's video list
- Video not in hashtag searches
```

---

## 🔒 Security Testing (Must Test)

### Test 1: Unauthorized Upload Attempt
```bash
Method: InitiateUpload
Headers: NO X-User-ID header

✅ Expected: UNAUTHENTICATED error
```

### Test 2: Update Other User's Video
```bash
Create two users
User A uploads video
User B attempts to update User A's video

✅ Expected: PERMISSION_DENIED error
```

### Test 3: View Private Video
```bash
User A uploads private video
User B attempts to view it

✅ Expected: PERMISSION_DENIED or NOT_FOUND
```

### Test 4: Delete Other User's Video
```bash
User A uploads video
User B attempts to delete it

✅ Expected: PERMISSION_DENIED error
```

---

## ⚠️ Edge Cases & Error Scenarios

### Invalid File Types
```bash
Method: InitiateUpload
Request: { "content_type": "application/pdf" }

✅ Expected: INVALID_ARGUMENT error
```

### File Too Large
```bash
Method: InitiateUpload
Request: { "file_size": 524288001 } # > 500MB

✅ Expected: INVALID_ARGUMENT - "file size exceeds maximum"
```

### Invalid Video ID
```bash
Method: GetVideo
Request: { "id": "invalid-uuid" }

✅ Expected: NOT_FOUND error
```

### Expired Upload URL
```bash
1. Initiate upload
2. Wait 16+ minutes
3. Attempt R2 upload

✅ Expected: 403 Forbidden from R2
```

### Invalid ETag
```bash
Method: ConfirmUpload
Request: { "etag": "wrong-etag" }

✅ Expected: INVALID_ARGUMENT error
```

---

## 📊 Performance Benchmarks

### Response Time Targets

| Endpoint | Target | Warning | Critical |
|----------|--------|---------|----------|
| InitiateUpload | < 200ms | > 500ms | > 1s |
| ConfirmUpload | < 300ms | > 700ms | > 1.5s |
| GetVideo | < 150ms | > 400ms | > 800ms |
| GetUserVideos | < 250ms | > 600ms | > 1.2s |
| GetPlaybackURLs | < 100ms | > 300ms | > 600ms |
| IncrementViewCount | < 100ms | > 250ms | > 500ms |
| UpdateVideo | < 200ms | > 500ms | > 1s |
| DeleteVideo | < 150ms | > 400ms | > 800ms |

### Load Testing Scenarios

#### Concurrent Uploads
```bash
Scenario: 10 users uploading simultaneously
Expected: All succeed within 2s
Test: Use Apache Bench or k6
```

#### High Read Traffic
```bash
Scenario: 100 concurrent GetVideo requests
Expected: < 300ms average response time
Test: ab -n 100 -c 10 [endpoint]
```

---

## 🐛 Common Issues & Solutions

### Issue: "unauthenticated" error
**Cause:** Missing X-User-ID header
**Solution:** Add header with valid user ID

### Issue: Video stuck in PROCESSING
**Cause:** Kafka not running or processing service down
**Solution:**
```bash
docker ps | grep kafka
docker restart vihi-kafka
# Check processing service logs
```

### Issue: R2 upload fails with 403
**Cause:** Expired presigned URL or wrong credentials
**Solution:**
- Verify R2 credentials in .env
- Re-initiate upload (new presigned URL)
- Check expiresAt timestamp

### Issue: Cannot access playback URLs
**Cause:** R2 bucket not public or wrong public URL
**Solution:**
- Verify R2 bucket public access settings
- Check S3_PUBLIC_URL in .env
- Test URL in browser directly

### Issue: Database connection errors
**Cause:** PostgreSQL container not running
**Solution:**
```bash
docker ps | grep postgres
docker-compose up -d postgres
# Wait 10s for startup
```

### Issue: "video not found" after upload
**Cause:** Transaction not committed or database issue
**Solution:**
- Check video service logs
- Verify DATABASE_URL in .env
- Check PostgreSQL container status

---

## 🔍 Debugging Checklist

When a test fails, check in this order:

1. **Service Logs**
   ```bash
   tail -f /path/to/video-service/nohup.out
   ```

2. **Gateway Logs**
   ```bash
   # Check if request reached gateway
   tail -f /path/to/gateway/nohup.out
   ```

3. **Infrastructure Status**
   ```bash
   docker ps
   # All should show "healthy" status
   ```

4. **Database State**
   ```bash
   psql postgres://vihi:vihi123@localhost:5432/vihi_db
   SELECT * FROM videos WHERE id = 'video-id';
   ```

5. **Redis Cache**
   ```bash
   redis-cli
   KEYS *video*
   GET video:video-id
   ```

6. **Kafka Messages**
   ```bash
   docker exec -it vihi-kafka kafka-console-consumer \
     --bootstrap-server localhost:9092 \
     --topic video-processing \
     --from-beginning
   ```

7. **R2 Storage**
   - Check Cloudflare R2 dashboard
   - Verify bucket "certainity" exists
   - Check file uploaded successfully

---

## 📝 Test Data Management

### Create Test Videos
```bash
# Generate test video files
ffmpeg -f lavfi -i testsrc=duration=10:size=1920x1080:rate=30 \
  -pix_fmt yuv420p test-video-1080p.mp4

ffmpeg -f lavfi -i testsrc=duration=5:size=1280x720:rate=30 \
  -pix_fmt yuv420p test-video-720p.mp4
```

### Cleanup Test Data
```bash
# Delete test videos from database
psql postgres://vihi:vihi123@localhost:5432/vihi_db <<EOF
DELETE FROM videos WHERE description LIKE '%test%';
DELETE FROM hashtags WHERE tag LIKE '%test%';
EOF

# Clear Redis cache
redis-cli FLUSHDB
```

### Reset Test Environment
```bash
# Stop all services
pkill -f user-service
pkill -f video-service
pkill -f gateway

# Restart infrastructure
docker-compose down
docker-compose up -d

# Wait for health checks
sleep 15

# Restart services
# (Run startup commands again)
```

---

## ✅ Definition of Done (DoD)

Before marking a feature as "complete", ensure:

- [ ] All critical path tests passed
- [ ] Security tests passed (auth, authorization)
- [ ] Edge cases handled gracefully
- [ ] Error messages clear and helpful
- [ ] Response times meet benchmarks
- [ ] Database transactions atomic
- [ ] Logs provide sufficient debugging info
- [ ] No sensitive data leaked in responses/logs
- [ ] API documented in API_TESTING_GUIDE.md
- [ ] Integration tests with gateway working

---

## 🎯 Test Coverage Goals

### Current Coverage Targets
- **Unit Tests:** > 80%
- **Integration Tests:** > 60%
- **E2E Tests:** 100% of critical paths

### Priority Testing Areas
1. **P0 (Blocker):** Authentication, Upload Flow, Video Retrieval
2. **P1 (Critical):** Search, Updates, Deletions
3. **P2 (Important):** Engagement, Edge Cases
4. **P3 (Nice to Have):** Performance, Load Testing

---

## 📞 Escalation & Support

### Service Down
1. Check service logs
2. Restart service
3. If issue persists, notify DevOps team

### Data Corruption
1. DO NOT restart services
2. Capture current state (DB snapshot, logs)
3. Notify backend team immediately

### Performance Degradation
1. Check infrastructure resources (CPU, memory, disk)
2. Review recent deployments
3. Scale horizontally if needed

---

## 📚 Additional Resources

- **Full Test Plan:** `/Users/satish/Desktop/neosenth/COMPREHENSIVE_TEST_PLAN.md`
- **API Reference:** `/Users/satish/Desktop/neosenth/API_TESTING_GUIDE.md`
- **Service Summary:** `VIHI_VIDEO_SERVICE_SUMMARY.md`
- **Architecture Docs:** `../docs/ARCHITECTURE.md` (if exists)

---

**Document Version:** 1.0
**Last Updated:** 2026-01-10
**Maintained By:** Video Service Team

---

**Happy Testing! 🚀**
