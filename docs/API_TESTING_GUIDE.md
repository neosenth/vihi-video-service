# VIHI Video Service - API Testing Guide

Complete end-to-end testing guide for the VIHI platform using Postman or curl.

## 🌐 Service URLs

- **Gateway**: `http://localhost:8000` (Main entry point)
- **User Service**: `http://localhost:8001` (via gateway)
- **Video Service**: `http://localhost:8002` (via gateway)

---

## 📋 Complete E2E Test Flow

### **1️⃣ User Registration**

Create a new user account.

**Endpoint:** `POST http://localhost:8000/user.v1.UserService/CreateUser`

**Headers:**
```
Content-Type: application/json
```

**Body:**
```json
{
  "username": "testuser",
  "email": "test@example.com",
  "password": "password123"
}
```

**cURL:**
```bash
curl -X POST http://localhost:8000/user.v1.UserService/CreateUser \
  -H "Content-Type: application/json" \
  -d '{
    "username": "testuser",
    "email": "test@example.com",
    "password": "password123"
  }'
```

**Expected Response:**
```json
{
  "user": {
    "id": "0e532679-45ab-4406-8abc-5571a2d17420",
    "username": "testuser",
    "email": "test@example.com",
    "authProvider": "AUTH_PROVIDER_LOCAL",
    "canChangeUsername": true,
    "hasPassword": true,
    "role": "USER_ROLE_USER",
    "createdAt": "1768065802",
    "updatedAt": "1768065802"
  }
}
```

**💡 Save the `user.id` for subsequent requests!**

---

### **2️⃣ User Authentication**

Login and get access tokens.

**Endpoint:** `POST http://localhost:8000/user.v1.UserService/Authenticate`

**Headers:**
```
Content-Type: application/json
```

**Body:**
```json
{
  "email": "test@example.com",
  "password": "password123"
}
```

**cURL:**
```bash
curl -X POST http://localhost:8000/user.v1.UserService/Authenticate \
  -H "Content-Type: application/json" \
  -d '{
    "email": "test@example.com",
    "password": "password123"
  }'
```

**Expected Response:**
```json
{
  "user": {
    "id": "0e532679-45ab-4406-8abc-5571a2d17420",
    "username": "testuser",
    "email": "test@example.com"
  },
  "accessToken": "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9...",
  "refreshToken": "refresh-token-here",
  "expiresAt": 1234567890
}
```

**💡 Save the `accessToken` and `user.id` for authenticated requests!**

---

### **3️⃣ Initiate Video Upload**

Get a presigned Cloudflare R2 URL for direct video upload.

**Endpoint:** `POST http://localhost:8000/video.v1.VideoService/InitiateUpload`

**Headers:**
```
Content-Type: application/json
X-User-ID: 0e532679-45ab-4406-8abc-5571a2d17420
```

**Body:**
```json
{
  "filename": "my-video.mp4",
  "file_size": 5242880,
  "content_type": "video/mp4",
  "description": "My first video upload!",
  "visibility": "VIDEO_VISIBILITY_PUBLIC",
  "hashtags": ["test", "demo"],
  "mentions": []
}
```

**cURL:**
```bash
curl -X POST http://localhost:8000/video.v1.VideoService/InitiateUpload \
  -H "Content-Type: application/json" \
  -H "X-User-ID: 0e532679-45ab-4406-8abc-5571a2d17420" \
  -d '{
    "filename": "my-video.mp4",
    "file_size": 5242880,
    "content_type": "video/mp4",
    "description": "My first video upload!",
    "visibility": "VIDEO_VISIBILITY_PUBLIC",
    "hashtags": ["test", "demo"],
    "mentions": []
  }'
```

**Expected Response:**
```json
{
  "videoId": "a1b2c3d4-e5f6-7890-abcd-ef1234567890",
  "uploadUrl": "https://132e8c99c8b82c75e31ee2c50721887e.r2.cloudflarestorage.com/certainity/videos/source/a1b2c3d4-e5f6-7890-abcd-ef1234567890.mp4?X-Amz-Algorithm=AWS4-HMAC-SHA256&X-Amz-Credential=...",
  "headers": {
    "Content-Type": "video/mp4"
  },
  "expiresAt": "1768069402",
  "isMultipart": false
}
```

**💡 Save the `videoId` and `uploadUrl` for the next step!**

**🔥 Important:** This `uploadUrl` is a Cloudflare R2 presigned URL that allows direct upload from client to R2!

---

### **4️⃣ Upload Video to Cloudflare R2**

Upload the actual video file directly to Cloudflare R2 using the presigned URL.

**Endpoint:** `PUT <uploadUrl-from-step-3>`

**Headers:**
```
Content-Type: video/mp4
```

**Body:**
- Binary file data (your video file)

**cURL:**
```bash
curl -X PUT "<paste-uploadUrl-here>" \
  -H "Content-Type: video/mp4" \
  --data-binary @/path/to/your/video.mp4 \
  -i
```

**Expected Response:**
```
HTTP/1.1 200 OK
ETag: "d41d8cd98f00b204e9800998ecf8427e"
Content-Length: 0
```

**💡 Save the `ETag` value from the response headers!**

**🚀 This uploads directly to Cloudflare R2, bypassing your backend server!**

---

### **5️⃣ Confirm Upload**

Notify the backend that the upload is complete and trigger video processing.

**Endpoint:** `POST http://localhost:8000/video.v1.VideoService/ConfirmUpload`

**Headers:**
```
Content-Type: application/json
X-User-ID: 0e532679-45ab-4406-8abc-5571a2d17420
```

**Body:**
```json
{
  "videoId": "a1b2c3d4-e5f6-7890-abcd-ef1234567890",
  "etag": "d41d8cd98f00b204e9800998ecf8427e"
}
```

**cURL:**
```bash
curl -X POST http://localhost:8000/video.v1.VideoService/ConfirmUpload \
  -H "Content-Type: application/json" \
  -H "X-User-ID: 0e532679-45ab-4406-8abc-5571a2d17420" \
  -d '{
    "videoId": "a1b2c3d4-e5f6-7890-abcd-ef1234567890",
    "etag": "d41d8cd98f00b204e9800998ecf8427e"
  }'
```

**Expected Response:**
```json
{
  "video": {
    "id": "a1b2c3d4-e5f6-7890-abcd-ef1234567890",
    "userId": "0e532679-45ab-4406-8abc-5571a2d17420",
    "description": "My first video upload!",
    "status": "VIDEO_STATUS_PROCESSING",
    "visibility": "VIDEO_VISIBILITY_PUBLIC",
    "hashtags": ["test", "demo"],
    "createdAt": "1768065802"
  },
  "processingJobId": "kafka-processing-job-id"
}
```

**💡 Video is now queued for processing (transcoding to multiple qualities)!**

---

### **6️⃣ Get Video Details**

Retrieve information about a specific video.

**Endpoint:** `POST http://localhost:8000/video.v1.VideoService/GetVideo`

**Headers:**
```
Content-Type: application/json
X-User-ID: 0e532679-45ab-4406-8abc-5571a2d17420
```

**Body:**
```json
{
  "id": "a1b2c3d4-e5f6-7890-abcd-ef1234567890"
}
```

**cURL:**
```bash
curl -X POST http://localhost:8000/video.v1.VideoService/GetVideo \
  -H "Content-Type: application/json" \
  -H "X-User-ID: 0e532679-45ab-4406-8abc-5571a2d17420" \
  -d '{
    "id": "a1b2c3d4-e5f6-7890-abcd-ef1234567890"
  }'
```

**Expected Response:**
```json
{
  "video": {
    "id": "a1b2c3d4-e5f6-7890-abcd-ef1234567890",
    "userId": "0e532679-45ab-4406-8abc-5571a2d17420",
    "description": "My first video upload!",
    "status": "VIDEO_STATUS_READY",
    "visibility": "VIDEO_VISIBILITY_PUBLIC",
    "thumbnailUrl": "https://pub-f4545376ce354c42a3f0e3986f0f5047.r2.dev/videos/{userId}/{videoId}/thumbnail/default.jpg",
    "videoUrl": "https://pub-f4545376ce354c42a3f0e3986f0f5047.r2.dev/videos/...",
    "hashtags": ["test", "demo"],
    "viewCount": "0",
    "likeCount": "0",
    "commentCount": "0",
    "shareCount": "0",
    "creator": {
      "id": "0e532679-45ab-4406-8abc-5571a2d17420",
      "username": "testuser"
    }
  }
}
```

---

### **7️⃣ Get Playback URLs**

Get all available video quality options and HLS playlist.

**Endpoint:** `POST http://localhost:8000/video.v1.VideoService/GetPlaybackURLs`

**Headers:**
```
Content-Type: application/json
X-User-ID: 0e532679-45ab-4406-8abc-5571a2d17420
```

**Body:**
```json
{
  "videoId": "a1b2c3d4-e5f6-7890-abcd-ef1234567890"
}
```

**cURL:**
```bash
curl -X POST http://localhost:8000/video.v1.VideoService/GetPlaybackURLs \
  -H "Content-Type: application/json" \
  -H "X-User-ID: 0e532679-45ab-4406-8abc-5571a2d17420" \
  -d '{
    "videoId": "a1b2c3d4-e5f6-7890-abcd-ef1234567890"
  }'
```

**Expected Response:**
```json
{
  "videoId": "a1b2c3d4-e5f6-7890-abcd-ef1234567890",
  "qualities": [
    {
      "quality": "1080p",
      "url": "https://pub-f4545376ce354c42a3f0e3986f0f5047.r2.dev/videos/1080p/...",
      "width": 1920,
      "height": 1080,
      "bitrate": "5000000",
      "fileSize": "15728640"
    },
    {
      "quality": "720p",
      "url": "https://pub-f4545376ce354c42a3f0e3986f0f5047.r2.dev/videos/720p/...",
      "width": 1280,
      "height": 720,
      "bitrate": "2500000",
      "fileSize": "7864320"
    },
    {
      "quality": "480p",
      "url": "https://pub-f4545376ce354c42a3f0e3986f0f5047.r2.dev/videos/480p/...",
      "width": 854,
      "height": 480,
      "bitrate": "1000000",
      "fileSize": "3145728"
    }
  ],
  "hlsUrl": "https://pub-f4545376ce354c42a3f0e3986f0f5047.r2.dev/videos/hls/.../playlist.m3u8",
  "thumbnailUrl": "https://pub-f4545376ce354c42a3f0e3986f0f5047.r2.dev/videos/{userId}/{videoId}/thumbnail/default.jpg",
  "previewUrl": "https://pub-f4545376ce354c42a3f0e3986f0f5047.r2.dev/previews/..."
}
```

---

### **8️⃣ Get User's Videos**

List all videos uploaded by a specific user.

**Endpoint:** `POST http://localhost:8000/video.v1.VideoService/GetUserVideos`

**Headers:**
```
Content-Type: application/json
X-User-ID: 0e532679-45ab-4406-8abc-5571a2d17420
```

**Body:**
```json
{
  "userId": "0e532679-45ab-4406-8abc-5571a2d17420",
  "pagination": {
    "page": 1,
    "pageSize": 20
  }
}
```

**cURL:**
```bash
curl -X POST http://localhost:8000/video.v1.VideoService/GetUserVideos \
  -H "Content-Type: application/json" \
  -H "X-User-ID: 0e532679-45ab-4406-8abc-5571a2d17420" \
  -d '{
    "userId": "0e532679-45ab-4406-8abc-5571a2d17420",
    "pagination": {
      "page": 1,
      "pageSize": 20
    }
  }'
```

**Expected Response:**
```json
{
  "videos": [
    {
      "id": "a1b2c3d4-e5f6-7890-abcd-ef1234567890",
      "description": "My first video upload!",
      "status": "VIDEO_STATUS_READY",
      "thumbnailUrl": "...",
      "viewCount": "0"
    }
  ],
  "pagination": {
    "page": 1,
    "pageSize": 20,
    "totalPages": 1,
    "totalItems": 1,
    "hasNext": false,
    "hasPrevious": false
  }
}
```

---

### **9️⃣ Search Videos by Hashtag**

Find videos using a specific hashtag.

**Endpoint:** `POST http://localhost:8000/video.v1.VideoService/GetVideosByHashtag`

**Headers:**
```
Content-Type: application/json
```

**Body:**
```json
{
  "hashtag": "test",
  "pagination": {
    "page": 1,
    "pageSize": 20
  }
}
```

**cURL:**
```bash
curl -X POST http://localhost:8000/video.v1.VideoService/GetVideosByHashtag \
  -H "Content-Type: application/json" \
  -d '{
    "hashtag": "test",
    "pagination": {
      "page": 1,
      "pageSize": 20
    }
  }'
```

---

### **🔟 Get Trending Sounds**

Get the most popular audio tracks being used.

**Endpoint:** `POST http://localhost:8000/video.v1.VideoService/GetTrendingSounds`

**Headers:**
```
Content-Type: application/json
```

**Body:**
```json
{
  "limit": 10
}
```

**cURL:**
```bash
curl -X POST http://localhost:8000/video.v1.VideoService/GetTrendingSounds \
  -H "Content-Type: application/json" \
  -d '{
    "limit": 10
  }'
```

**Expected Response:**
```json
{
  "sounds": []
}
```

---

### **1️⃣1️⃣ Increment View Count**

Record a video view.

**Endpoint:** `POST http://localhost:8000/video.v1.VideoService/IncrementViewCount`

**Headers:**
```
Content-Type: application/json
X-User-ID: 0e532679-45ab-4406-8abc-5571a2d17420
```

**Body:**
```json
{
  "videoId": "a1b2c3d4-e5f6-7890-abcd-ef1234567890",
  "viewerId": "0e532679-45ab-4406-8abc-5571a2d17420"
}
```

**cURL:**
```bash
curl -X POST http://localhost:8000/video.v1.VideoService/IncrementViewCount \
  -H "Content-Type: application/json" \
  -H "X-User-ID: 0e532679-45ab-4406-8abc-5571a2d17420" \
  -d '{
    "videoId": "a1b2c3d4-e5f6-7890-abcd-ef1234567890",
    "viewerId": "0e532679-45ab-4406-8abc-5571a2d17420"
  }'
```

**Expected Response:**
```json
{
  "viewCount": "1"
}
```

---

### **1️⃣2️⃣ Update Video**

Update video metadata (description, visibility, hashtags).

**Endpoint:** `POST http://localhost:8000/video.v1.VideoService/UpdateVideo`

**Headers:**
```
Content-Type: application/json
X-User-ID: 0e532679-45ab-4406-8abc-5571a2d17420
```

**Body:**
```json
{
  "id": "a1b2c3d4-e5f6-7890-abcd-ef1234567890",
  "description": "Updated video description!",
  "visibility": "VIDEO_VISIBILITY_PRIVATE",
  "hashtags": ["updated", "newhashtag"]
}
```

**cURL:**
```bash
curl -X POST http://localhost:8000/video.v1.VideoService/UpdateVideo \
  -H "Content-Type: application/json" \
  -H "X-User-ID: 0e532679-45ab-4406-8abc-5571a2d17420" \
  -d '{
    "id": "a1b2c3d4-e5f6-7890-abcd-ef1234567890",
    "description": "Updated video description!",
    "visibility": "VIDEO_VISIBILITY_PRIVATE",
    "hashtags": ["updated", "newhashtag"]
  }'
```

---

### **1️⃣3️⃣ Delete Video**

Soft delete a video (marks as deleted, doesn't physically remove).

**Endpoint:** `POST http://localhost:8000/video.v1.VideoService/DeleteVideo`

**Headers:**
```
Content-Type: application/json
X-User-ID: 0e532679-45ab-4406-8abc-5571a2d17420
```

**Body:**
```json
{
  "id": "a1b2c3d4-e5f6-7890-abcd-ef1234567890"
}
```

**cURL:**
```bash
curl -X POST http://localhost:8000/video.v1.VideoService/DeleteVideo \
  -H "Content-Type: application/json" \
  -H "X-User-ID: 0e532679-45ab-4406-8abc-5571a2d17420" \
  -d '{
    "id": "a1b2c3d4-e5f6-7890-abcd-ef1234567890"
  }'
```

**Expected Response:**
```json
{
  "success": true
}
```

---

## 🔑 Key Notes

### Authentication
- **X-User-ID Header**: Currently used for authentication
- In production, the gateway will validate JWT tokens and extract the user ID
- For testing, manually pass the user ID from the CreateUser response

### Cloudflare R2 Integration
- **Step 3** generates a presigned R2 URL
- **Step 4** uploads **directly to Cloudflare R2** (not through your backend!)
- This dramatically reduces backend load and improves upload speed
- Presigned URLs expire after 15 minutes (configurable)

### Video Processing
- After ConfirmUpload, video enters processing queue (Kafka)
- Processing includes:
  - Transcoding to multiple qualities (1080p, 720p, 480p)
  - Thumbnail generation
  - HLS playlist creation
- Status changes: `PENDING` → `UPLOADING` → `PROCESSING` → `READY`

### File Size Limits
- Max video size: 500MB (configurable via `MAX_VIDEO_SIZE`)
- Max thumbnail size: 5MB (configurable via `MAX_THUMBNAIL_SIZE`)
- Files over 100MB use multipart upload

---

## 📊 Testing Checklist

- [ ] User registration works
- [ ] User authentication returns tokens
- [ ] Initiate upload returns R2 presigned URL
- [ ] Direct upload to R2 succeeds
- [ ] Confirm upload triggers processing
- [ ] Get video returns correct metadata
- [ ] Playback URLs include multiple qualities
- [ ] User videos list works with pagination
- [ ] Hashtag search finds videos
- [ ] View count increments correctly
- [ ] Update video modifies metadata
- [ ] Delete video soft-deletes the record

---

## 🐛 Troubleshooting

### "unauthorized" error
- Make sure you include the `X-User-ID` header
- Use the exact user ID from CreateUser response

### Upload URL expired
- Presigned URLs expire after 15 minutes
- Generate a new URL by calling InitiateUpload again

### Video stuck in PROCESSING
- Check if Kafka is running: `docker ps | grep kafka`
- Check if video processing service is running
- View video service logs for errors

### Connection refused
- Verify services are running: `lsof -i :8000 -i :8001 -i :8002`
- Check service logs for startup errors

---

## 📂 Service Information

**Running Services:**
- Gateway: `http://localhost:8000`
- User Service: `http://localhost:8001`
- Video Service: `http://localhost:8002`

**Infrastructure:**
- PostgreSQL: `localhost:5432`
- Redis: `localhost:6379`
- Kafka: `localhost:9092`
- MinIO (local): `localhost:9000` (not used in production)

**Cloudflare R2:**
- Bucket: `certainity`
- Public URL: `https://pub-f4545376ce354c42a3f0e3986f0f5047.r2.dev`
- Region: `auto`

---

**Happy Testing! 🚀**
