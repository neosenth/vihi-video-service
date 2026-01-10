# VIHI Video Service - API & User Flow Summary

## 📋 Table of Contents
1. [Service Overview](#service-overview)
2. [API Endpoints](#api-endpoints)
3. [User Flows](#user-flows)
4. [Data Models](#data-models)
5. [Architecture Components](#architecture-components)
6. [Database Schema](#database-schema)
7. [External Dependencies](#external-dependencies)

---

## 🎯 Service Overview

**Service Name:** vihi-video-service
**Port:** 8002 (configurable via `SERVER_PORT`)
**Protocol:** ConnectRPC (supports REST, gRPC, gRPC-Web)
**Language:** Go 1.25.1
**Purpose:** Video upload, processing, storage, and retrieval service

### Key Features
- ✅ Presigned URL-based video uploads (S3 direct upload)
- ✅ Multipart upload support for large videos (>100MB)
- ✅ Video transcoding orchestration via Kafka
- ✅ Hashtag and mention support
- ✅ Geolocation-based video discovery
- ✅ Sound/audio library with reusable sounds
- ✅ Multiple quality levels (1080p, 720p, 480p)
- ✅ Public/private video visibility
- ✅ View count tracking

---

## 📡 API Endpoints

### 1. Upload Flow (Presigned URL - Primary Method)

#### 1.1 InitiateUpload
**RPC:** `video.v1.VideoService/InitiateUpload`
**Auth:** Required
**Purpose:** Initiate a video upload and get presigned S3 URLs

**Request:**
```protobuf
{
  "filename": string,
  "file_size": int64,
  "content_type": string,  // "video/mp4", "video/webm", "video/quicktime"
  "description": string (optional),
  "visibility": VideoVisibility (optional),
  "location": Location (optional),
  "hashtags": []string,
  "mentions": []string,
  "sound_id": string (optional),
  "sound_start_ms": int32 (optional)
}
```

**Response:**
```protobuf
{
  "video_id": string,
  "upload_url": string,        // Presigned S3 PUT URL
  "upload_id": string,          // For multipart uploads
  "headers": map<string, string>,
  "expires_at": int64,
  "is_multipart": bool,
  "parts": [                    // If multipart
    {
      "part_number": int32,
      "upload_url": string,
      "start_byte": int64,
      "end_byte": int64
    }
  ]
}
```

**Handler:** `internal/handler/video.go:65`
**Service:** `internal/service/video.go:145`

**Business Logic:**
1. Validates content type (video/mp4, video/webm, video/quicktime, video/x-m4v)
2. Validates file size (max 500MB default)
3. Creates video record with status `pending`
4. Processes hashtags and creates hashtag records
5. Generates presigned S3 upload URL(s)
6. For files >100MB, creates multipart upload with multiple presigned URLs
7. Creates upload session record
8. Returns upload URLs valid for 15 minutes

---

#### 1.2 ConfirmUpload
**RPC:** `video.v1.VideoService/ConfirmUpload`
**Auth:** Required
**Purpose:** Confirm video was uploaded and trigger processing

**Request:**
```protobuf
{
  "video_id": string,
  "etag": string,              // S3 ETag from upload
  "parts": [                   // For multipart uploads
    {
      "part_number": int32,
      "etag": string
    }
  ]
}
```

**Response:**
```protobuf
{
  "video": Video,
  "processing_job_id": string
}
```

**Handler:** `internal/handler/video.go:139`
**Service:** `internal/service/video.go:269`

**Business Logic:**
1. Verifies video ownership
2. Checks upload session hasn't expired
3. For multipart uploads, completes the S3 multipart upload
4. Verifies file exists in S3 with HeadObject
5. Creates video_file record with type `source`
6. Updates video status to `processing`
7. Publishes `VideoUploadCompletedEvent` to Kafka topic `video-processing`
8. Returns video with processing job ID

**Kafka Event Published:**
```go
{
  "VideoID": uuid,
  "UserID": uuid,
  "SourceFile": {
    "Bucket": string,
    "Key": string
  },
  "RequestedQualities": ["1080p", "720p", "480p"],
  "ExtractAudio": true
}
```

---

#### 1.3 CancelUpload
**RPC:** `video.v1.VideoService/CancelUpload`
**Auth:** Required
**Purpose:** Cancel an in-progress upload

**Request:**
```protobuf
{
  "video_id": string
}
```

**Response:**
```protobuf
{
  "success": bool
}
```

**Handler:** `internal/handler/video.go:183`
**Service:** `internal/service/video.go:387`

**Business Logic:**
1. Verifies ownership
2. Can only cancel pending uploads
3. Aborts S3 multipart upload if exists
4. Hard deletes video record from database

---

### 2. Direct Upload (Fallback Method)

#### 2.1 UploadVideoDirect
**RPC:** `video.v1.VideoService/UploadVideoDirect`
**Auth:** Required
**Purpose:** Server-side upload for small files or when presigned upload fails

**Request:**
```protobuf
{
  "video_data": bytes,
  "filename": string,
  "content_type": string,
  "description": string (optional),
  "visibility": VideoVisibility (optional),
  "location": Location (optional),
  "hashtags": []string,
  "mentions": []string,
  "sound_id": string (optional),
  "sound_start_ms": int32 (optional)
}
```

**Response:**
```protobuf
{
  "video": Video,
  "processing_job_id": string
}
```

**Handler:** `internal/handler/video.go:207`
**Service:** `internal/service/video.go:448`

**Business Logic:**
1. Validates content type and size
2. Creates video record with status `processing`
3. Uploads video data to S3 via server
4. Creates video_file record
5. Publishes to Kafka for processing
6. Returns video immediately

---

### 3. Thumbnail Management

#### 3.1 InitiateThumbnailUpload
**RPC:** `video.v1.VideoService/InitiateThumbnailUpload`
**Auth:** Required

**Request:**
```protobuf
{
  "video_id": string,
  "filename": string,
  "file_size": int64,
  "content_type": string  // "image/jpeg", "image/png", "image/webp", "image/gif"
}
```

**Response:**
```protobuf
{
  "upload_url": string,
  "headers": map<string, string>,
  "expires_at": int64
}
```

**Handler:** `internal/handler/video.go:263`
**Service:** `internal/service/video.go:567`

---

#### 3.2 ConfirmThumbnailUpload
**RPC:** `video.v1.VideoService/ConfirmThumbnailUpload`
**Auth:** Required

**Request:**
```protobuf
{
  "video_id": string,
  "etag": string
}
```

**Response:**
```protobuf
{
  "video": Video
}
```

**Handler:** `internal/handler/video.go:300`
**Service:** `internal/service/video.go:611`

**Business Logic:**
1. Deletes existing thumbnail if present
2. Creates thumbnail file record
3. Publishes `ThumbnailUploadedEvent` to Kafka

---

#### 3.3 UploadThumbnailDirect
**RPC:** `video.v1.VideoService/UploadThumbnailDirect`
**Auth:** Required

**Request:**
```protobuf
{
  "video_id": string,
  "thumbnail_data": bytes,
  "filename": string,
  "content_type": string
}
```

**Response:**
```protobuf
{
  "video": Video
}
```

**Handler:** `internal/handler/video.go:333`
**Service:** `internal/service/video.go:680`

---

### 4. Video CRUD Operations

#### 4.1 GetVideo
**RPC:** `video.v1.VideoService/GetVideo`
**Auth:** Optional (required for private videos)

**Request:**
```protobuf
{
  "id": string
}
```

**Response:**
```protobuf
{
  "video": Video
}
```

**Handler:** `internal/handler/video.go:368`
**Service:** `internal/service/video.go:741`

**Business Logic:**
1. Fetches video from database
2. Checks access permissions (public videos viewable by all, private only by owner)
3. Loads related data:
   - Video files (all qualities, thumbnails)
   - Sound information
   - Hashtags
   - Mentions
   - Creator info from User Service
4. Returns fully populated video object

---

#### 4.2 UpdateVideo
**RPC:** `video.v1.VideoService/UpdateVideo`
**Auth:** Required

**Request:**
```protobuf
{
  "id": string,
  "description": string (optional),
  "visibility": VideoVisibility (optional),
  "location": Location (optional),
  "hashtags": []string,
  "mentions": []string
}
```

**Response:**
```protobuf
{
  "video": Video
}
```

**Handler:** `internal/handler/video.go:392`
**Service:** `internal/service/video.go:775`

**Business Logic:**
1. Verifies ownership
2. Updates editable fields
3. Updates hashtags (creates new ones, removes old associations)
4. Returns updated video

---

#### 4.3 DeleteVideo
**RPC:** `video.v1.VideoService/DeleteVideo`
**Auth:** Required

**Request:**
```protobuf
{
  "id": string
}
```

**Response:**
```protobuf
{
  "success": bool
}
```

**Handler:** `internal/handler/video.go:442`
**Service:** `internal/service/video.go:821`

**Business Logic:**
1. Verifies ownership
2. Soft deletes video (marks as deleted)
3. Publishes `VideoDeletedEvent` to Kafka for S3 cleanup
4. Returns success

**Kafka Event:**
```go
{
  "VideoID": uuid,
  "UserID": uuid,
  "Files": [
    {
      "Bucket": string,
      "Key": string
    }
  ]
}
```

---

#### 4.4 GetUserVideos
**RPC:** `video.v1.VideoService/GetUserVideos`
**Auth:** Optional

**Request:**
```protobuf
{
  "user_id": string,
  "pagination": PaginationRequest,
  "visibility": VideoVisibility (optional)
}
```

**Response:**
```protobuf
{
  "videos": []Video,
  "pagination": PaginationResponse
}
```

**Handler:** `internal/handler/video.go:466`
**Service:** `internal/service/video.go:870`

**Business Logic:**
1. If requester is not the video owner, only returns public videos
2. If requester is the owner, returns videos based on visibility filter
3. Paginates results (default 20, max 100 per page)
4. Loads relations for each video

---

#### 4.5 ListVideos
**RPC:** `video.v1.VideoService/ListVideos`
**Auth:** Optional

**Request:**
```protobuf
{
  "pagination": PaginationRequest,
  "status": VideoStatus (optional),
  "visibility": VideoVisibility (optional)
}
```

**Response:**
```protobuf
{
  "videos": []Video,
  "pagination": PaginationResponse
}
```

**Handler:** `internal/handler/video.go:499`
**Service:** `internal/service/video.go:897`

**Business Logic:**
1. Lists public, ready videos
2. Sorted by creation date descending
3. Loads relations for each video

---

### 5. Video Discovery

#### 5.1 GetVideosByHashtag
**RPC:** `video.v1.VideoService/GetVideosByHashtag`
**Auth:** Optional

**Request:**
```protobuf
{
  "hashtag": string,
  "pagination": PaginationRequest
}
```

**Response:**
```protobuf
{
  "videos": []Video,
  "pagination": PaginationResponse,
  "total_videos": int64
}
```

**Handler:** `internal/handler/video.go:519`
**Service:** `internal/service/video.go:916`

**Business Logic:**
1. Normalizes hashtag (removes #, lowercase)
2. Looks up hashtag record
3. Fetches video IDs associated with hashtag
4. Filters for public, ready videos only
5. Loads relations and returns

---

#### 5.2 GetVideosByLocation
**RPC:** `video.v1.VideoService/GetVideosByLocation`
**Auth:** Optional

**Request:**
```protobuf
{
  "latitude": double,
  "longitude": double,
  "radius_km": double,
  "pagination": PaginationRequest
}
```

**Response:**
```protobuf
{
  "videos": []Video,
  "pagination": PaginationResponse
}
```

**Handler:** `internal/handler/video.go:540`
**Service:** `internal/service/video.go:956`

**Business Logic:**
1. Searches for videos within specified radius
2. Uses spatial indexing for performance
3. Returns public videos only

---

#### 5.3 SearchVideos
**RPC:** `video.v1.VideoService/SearchVideos`
**Auth:** Optional

**Request:**
```protobuf
{
  "query": string,
  "pagination": PaginationRequest
}
```

**Response:**
```protobuf
{
  "videos": []Video,
  "pagination": PaginationResponse
}
```

**Handler:** `internal/handler/video.go:567`
**Service:** `internal/service/video.go:975`

**Business Logic:**
1. Full-text search on video descriptions
2. Uses PostgreSQL GIN index on `to_tsvector`
3. Returns public, ready videos

---

### 6. Sounds/Audio

#### 6.1 GetSound
**RPC:** `video.v1.VideoService/GetSound`
**Auth:** Optional

**Request:**
```protobuf
{
  "id": string
}
```

**Response:**
```protobuf
{
  "sound": Sound
}
```

**Handler:** `internal/handler/video.go:587`
**Service:** `internal/service/video.go:994`

---

#### 6.2 GetVideosBySound
**RPC:** `video.v1.VideoService/GetVideosBySound`
**Auth:** Optional

**Request:**
```protobuf
{
  "sound_id": string,
  "pagination": PaginationRequest
}
```

**Response:**
```protobuf
{
  "sound": Sound,
  "videos": []Video,
  "pagination": PaginationResponse
}
```

**Handler:** `internal/handler/video.go:609`
**Service:** `internal/service/video.go:1006`

**Business Logic:**
1. Fetches sound
2. Lists all videos using that sound
3. Loads relations for each video

---

#### 6.3 GetTrendingSounds
**RPC:** `video.v1.VideoService/GetTrendingSounds`
**Auth:** Optional

**Request:**
```protobuf
{
  "limit": int32
}
```

**Response:**
```protobuf
{
  "sounds": []Sound
}
```

**Handler:** `internal/handler/video.go:635`
**Service:** `internal/service/video.go:1031`

**Business Logic:**
1. Returns sounds sorted by `use_count` descending
2. Minimum use count of 10 (configurable)
3. Default limit 20, max 100

---

#### 6.4 SearchSounds
**RPC:** `video.v1.VideoService/SearchSounds`
**Auth:** Optional

**Request:**
```protobuf
{
  "query": string,
  "pagination": PaginationRequest
}
```

**Response:**
```protobuf
{
  "sounds": []Sound,
  "pagination": PaginationResponse
}
```

**Handler:** `internal/handler/video.go:652`
**Service:** `internal/service/video.go:1043`

**Business Logic:**
1. Full-text search on sound title
2. Uses PostgreSQL GIN index

---

### 7. Processing & Playback

#### 7.1 GetProcessingStatus
**RPC:** `video.v1.VideoService/GetProcessingStatus`
**Auth:** Required

**Request:**
```protobuf
{
  "video_id": string
}
```

**Response:**
```protobuf
{
  "video_id": string,
  "status": ProcessingStatus,  // "queued", "processing", "completed", "failed"
  "progress": int32,            // 0-100
  "error_message": string,
  "files": []VideoFile,
  "started_at": int64,
  "completed_at": int64
}
```

**Handler:** `internal/handler/video.go:672`
**Service:** `internal/service/video.go:1049`

**Business Logic:**
1. Verifies ownership
2. Calculates progress based on video status and completed files:
   - `pending`/`uploading`: 0-10%
   - `processing`: 20-95% (based on completed files)
   - `ready`: 100%
   - `failed`: 0%
3. Expected files: source + thumbnail + 3 qualities = 5 files

---

#### 7.2 GetPlaybackURLs
**RPC:** `video.v1.VideoService/GetPlaybackURLs`
**Auth:** Optional (required for private videos)

**Request:**
```protobuf
{
  "video_id": string
}
```

**Response:**
```protobuf
{
  "video_id": string,
  "qualities": [
    {
      "quality": string,      // "1080p", "720p", "480p", "original"
      "url": string,
      "width": int32,
      "height": int32,
      "bitrate": int64,
      "file_size": int64
    }
  ],
  "hls_url": string,
  "thumbnail_url": string,
  "preview_url": string
}
```

**Handler:** `internal/handler/video.go:708`
**Service:** `internal/service/video.go:1127`

**Business Logic:**
1. Checks access permissions
2. Verifies video status is `ready`
3. Fetches all ready video files
4. Returns URLs for all available qualities

---

#### 7.3 GetVideoStats
**RPC:** `video.v1.VideoService/GetVideoStats`
**Auth:** Optional

**Request:**
```protobuf
{
  "id": string
}
```

**Response:**
```protobuf
{
  "view_count": int64,
  "like_count": int64,
  "comment_count": int64,
  "share_count": int64,
  "save_count": int64
}
```

**Handler:** `internal/handler/video.go:748`
**Service:** Fetches from video record

---

#### 7.4 IncrementViewCount
**RPC:** `video.v1.VideoService/IncrementViewCount`
**Auth:** Optional

**Request:**
```protobuf
{
  "video_id": string,
  "viewer_id": string  // For deduplication
}
```

**Response:**
```protobuf
{
  "view_count": int64
}
```

**Handler:** `internal/handler/video.go:776`
**Service:** `internal/service/video.go:1214`

**Business Logic:**
1. Increments view count in database
2. In production, should use Redis for deduplication and write-behind caching

---

## 🔄 User Flows

### Flow 1: Video Upload (Presigned URL Method)

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                     VIDEO UPLOAD FLOW (PRESIGNED URL)                       │
└─────────────────────────────────────────────────────────────────────────────┘

Client                    Video Service           S3                  Kafka
  │                            │                   │                    │
  │ 1. InitiateUpload          │                   │                    │
  ├───────────────────────────>│                   │                    │
  │                            │ Create video      │                    │
  │                            │ (status=pending)  │                    │
  │                            │                   │                    │
  │                            │ Generate presigned │                   │
  │                            │ URL(s)             │                   │
  │                            ├──────────────────>│                    │
  │<───────────────────────────┤                   │                    │
  │ presigned URLs             │                   │                    │
  │ (expires in 15min)         │                   │                    │
  │                            │                   │                    │
  │ 2. Upload to S3 (PUT)      │                   │                    │
  ├────────────────────────────┼──────────────────>│                    │
  │                            │                   │                    │
  │<───────────────────────────┼───────────────────┤                    │
  │ ETag: "abc123..."          │                   │                    │
  │                            │                   │                    │
  │ 3. ConfirmUpload           │                   │                    │
  ├───────────────────────────>│                   │                    │
  │                            │ Verify upload     │                    │
  │                            ├──────────────────>│                    │
  │                            │ HeadObject        │                    │
  │                            │<──────────────────┤                    │
  │                            │ metadata          │                    │
  │                            │                   │                    │
  │                            │ Create video_file │                    │
  │                            │ Update status=    │                    │
  │                            │  processing       │                    │
  │                            │                   │                    │
  │                            │ Publish event     │                    │
  │                            ├────────────────────┼───────────────────>│
  │                            │ VideoUploadCompleted                   │
  │<───────────────────────────┤                   │                    │
  │ video, processing_job_id   │                   │                    │
  │                            │                   │                    │
  │ 4. Poll GetProcessingStatus│                   │                    │
  ├───────────────────────────>│                   │                    │
  │<───────────────────────────┤                   │                    │
  │ progress: 45%              │                   │                    │
  │                            │                   │                    │
  │                  [Processing Worker consumes Kafka event]           │
  │                  [Creates 1080p, 720p, 480p versions]               │
  │                  [Updates video status to 'ready']                  │
  │                            │                   │                    │
  │ 5. Poll again              │                   │                    │
  ├───────────────────────────>│                   │                    │
  │<───────────────────────────┤                   │                    │
  │ progress: 100%             │                   │                    │
  │ status: ready              │                   │                    │
```

**Key Steps:**
1. **InitiateUpload**: Client provides metadata, receives presigned URL(s)
2. **Direct S3 Upload**: Client uploads directly to S3 using presigned URL (no proxy through server)
3. **ConfirmUpload**: Client confirms upload with ETag, triggers processing
4. **Processing**: Kafka event consumed by processing worker (separate service)
5. **Polling**: Client polls for processing status until ready

**For Large Files (>100MB):**
- Multipart upload with multiple presigned URLs
- Client uploads each part separately
- Client must collect ETags from each part
- ConfirmUpload includes all part ETags to complete multipart upload

---

### Flow 2: Video Discovery & Playback

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                    VIDEO DISCOVERY & PLAYBACK FLOW                          │
└─────────────────────────────────────────────────────────────────────────────┘

Client                    Video Service           User Service        S3
  │                            │                        │             │
  │ 1. Search/Browse           │                        │             │
  │  (ListVideos, Search,      │                        │             │
  │   GetVideosByHashtag)      │                        │             │
  ├───────────────────────────>│                        │             │
  │                            │ Query DB               │             │
  │                            │ Load video metadata    │             │
  │                            │                        │             │
  │                            │ For each video:        │             │
  │                            │ Fetch creator info     │             │
  │                            ├───────────────────────>│             │
  │                            │<───────────────────────┤             │
  │                            │ UserSummary            │             │
  │<───────────────────────────┤                        │             │
  │ []Video with thumbnails    │                        │             │
  │                            │                        │             │
  │ 2. User selects video      │                        │             │
  │  GetVideo(id)              │                        │             │
  ├───────────────────────────>│                        │             │
  │<───────────────────────────┤                        │             │
  │ Full video metadata        │                        │             │
  │                            │                        │             │
  │ 3. Get playback URLs       │                        │             │
  │  GetPlaybackURLs(video_id) │                        │             │
  ├───────────────────────────>│                        │             │
  │                            │ Check permissions      │             │
  │                            │ Get ready files        │             │
  │<───────────────────────────┤                        │             │
  │ {                          │                        │             │
  │   qualities: [             │                        │             │
  │     {quality: "1080p",     │                        │             │
  │      url: "https://s3..."} │                        │             │
  │   ],                       │                        │             │
  │   hls_url: "https://...",  │                        │             │
  │   thumbnail_url: "..."     │                        │             │
  │ }                          │                        │             │
  │                            │                        │             │
  │ 4. Stream video            │                        │             │
  ├────────────────────────────┼────────────────────────┼────────────>│
  │<───────────────────────────┼────────────────────────┼─────────────┤
  │ Video data (HLS/MP4)       │                        │             │
  │                            │                        │             │
  │ 5. Track view              │                        │             │
  │  IncrementViewCount        │                        │             │
  ├───────────────────────────>│                        │             │
  │                            │ Update view_count      │             │
  │<───────────────────────────┤                        │             │
  │ new count                  │                        │             │
```

---

### Flow 3: Hashtag-based Discovery

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                        HASHTAG DISCOVERY FLOW                               │
└─────────────────────────────────────────────────────────────────────────────┘

1. User uploads video with hashtags
   InitiateUpload({ hashtags: ["travel", "sunset", "beach"] })

2. Service processes hashtags:
   - Normalizes: #travel → travel, #SUNSET → sunset
   - Creates or finds hashtag records
   - Creates video_hashtag associations
   - Increments hashtag.use_count (via trigger)

3. User searches for hashtag:
   GetVideosByHashtag({ hashtag: "#sunset" })

4. Service returns:
   - All public, ready videos with that hashtag
   - Sorted by created_at DESC
   - Paginated results
   - Total count of videos with this hashtag
```

**Hashtag Normalization:**
- Removes leading `#`
- Converts to lowercase
- Validates format (alphanumeric + underscores)
- Stored in `hashtags` table with `use_count`

---

### Flow 4: Location-based Discovery

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                      LOCATION-BASED DISCOVERY FLOW                          │
└─────────────────────────────────────────────────────────────────────────────┘

1. User uploads video with location:
   InitiateUpload({
     location: {
       latitude: 40.7128,
       longitude: -74.0060,
       place_name: "New York, NY",
       place_id: "ChIJOwg_06..."
     }
   })

2. Service stores:
   - location_lat, location_lng in videos table
   - place_name, place_id for display
   - Spatial index allows fast radius queries

3. User searches by location:
   GetVideosByLocation({
     latitude: 40.7128,
     longitude: -74.0060,
     radius_km: 5.0
   })

4. Service returns:
   - All public videos within 5km of coordinates
   - Uses spatial index for performance
   - Sorted by distance or created_at
```

---

## 📊 Data Models

### Video
```go
type Video struct {
    ID           uuid.UUID
    UserID       uuid.UUID
    Description  *string
    Status       string  // "pending", "uploading", "processing", "ready", "failed", "deleted"
    Visibility   string  // "public", "private"
    DurationMs   *int32
    SoundID      *uuid.UUID
    SoundStartMs *int32

    // Location
    LocationLat *float64
    LocationLng *float64
    PlaceName   *string
    PlaceID     *string

    // Stats
    ViewCount    int64
    LikeCount    int64
    CommentCount int64
    ShareCount   int64
    SaveCount    int64

    // Timestamps
    PublishedAt *time.Time
    CreatedAt   time.Time
    UpdatedAt   time.Time

    // Relations (not in DB)
    Sound    *Sound
    Hashtags []string
    Mentions []string
    Files    []VideoFile
    Creator  *UserSummary
}
```

### VideoFile
```go
type VideoFile struct {
    ID               uuid.UUID
    VideoID          uuid.UUID
    FileType         string  // "source", "hls", "progressive", "thumbnail", "preview"
    Quality          *string // "1080p", "720p", "480p", "original"
    S3Bucket         string
    S3Key            string
    FileSize         *int64
    MimeType         *string
    Width            *int32
    Height           *int32
    Bitrate          *int64
    ProcessingStatus string  // "pending", "processing", "completed", "failed"
    CreatedAt        time.Time
    UpdatedAt        time.Time
}
```

### Sound
```go
type Sound struct {
    ID              uuid.UUID
    Title           string
    Artist          *string
    OriginalVideoID *uuid.UUID
    S3Bucket        string
    S3Key           string
    DurationMs      *int32
    UseCount        int64
    IsOriginal      bool
    CoverURL        *string
    CreatedAt       time.Time
    UpdatedAt       time.Time
}
```

### UploadSession
```go
type UploadSession struct {
    ID             uuid.UUID
    VideoID        uuid.UUID
    UploadID       string  // S3 multipart upload ID
    S3Bucket       string
    S3Key          string
    FileSize       int64
    ContentType    string
    TotalParts     *int32
    CompletedParts int32
    Status         string  // "pending", "completed", "cancelled"
    ExpiresAt      time.Time
    CreatedAt      time.Time
    UpdatedAt      time.Time
}
```

### Hashtag
```go
type Hashtag struct {
    ID        uuid.UUID
    Name      string  // normalized (lowercase, no #)
    UseCount  int64   // auto-incremented by triggers
    CreatedAt time.Time
    UpdatedAt time.Time
}
```

---

## 🏗️ Architecture Components

### Service Layer (`internal/service/video.go`)
**Purpose:** Business logic and orchestration

**Key Responsibilities:**
1. Input validation (content types, file sizes)
2. Permission checks (ownership, visibility)
3. Database transaction coordination
4. S3 client orchestration
5. Kafka event publishing
6. User Service integration
7. Data relationship loading

**Dependencies:**
- S3 Client (presigned URLs, object operations)
- Kafka Publisher (async events)
- Redis (caching, view count deduplication)
- User Client (fetch creator info)
- Repositories (data access)

---

### Handler Layer (`internal/handler/video.go`)
**Purpose:** RPC transport layer

**Key Responsibilities:**
1. Auth context extraction (user_id from middleware)
2. Request validation
3. Proto <-> Domain model conversion
4. Error code mapping
5. Response formatting

**Auth Handling:**
```go
func getUserIDFromContext(ctx context.Context) (uuid.UUID, error) {
    userIDStr := ""
    if md, ok := ctx.Value("user_id").(string); ok {
        userIDStr = md
    }
    if userIDStr == "" {
        return uuid.Nil, errutil.ErrUnauthorized
    }
    return uuid.Parse(userIDStr)
}
```

---

### Repository Layer (`internal/repository/`)
**Purpose:** Data access abstraction

**Files:**
- `video.go`: Video CRUD, queries, counters
- `video_file.go`: File management
- `sound.go`: Sound library
- `hashtag.go`: Hashtag management
- `video_hashtag.go`: Video-hashtag associations
- `video_mention.go`: User mentions

**Example Queries:**
- `ListByUserID(userID, visibility, limit, offset)`
- `ListByLocation(lat, lng, radiusKm, limit, offset)`
- `SearchByDescription(query, limit, offset)`
- `GetByID(id)`
- `IncrementViewCount(id)`

---

### S3 Client (`pkg/s3/`)
**Purpose:** AWS S3 operations

**Key Operations:**
1. `GenerateVideoUploadURL()` - Presigned PUT URL for videos
2. `GenerateThumbnailUploadURL()` - Presigned PUT URL for thumbnails
3. `CompleteMultipartUpload()` - Finalize multipart upload
4. `AbortMultipartUpload()` - Cancel multipart upload
5. `HeadObject()` - Verify upload
6. `UploadObject()` - Direct server-side upload
7. `GetPublicURL()` - Generate CDN/public URL

**Configuration:**
- Support for AWS S3 and S3-compatible services (MinIO, etc.)
- Path-style or virtual-hosted-style URLs
- Multipart threshold: 100MB (configurable)
- Upload expiry: 15 minutes (configurable)

---

### Kafka Publisher (`pkg/kafka/`)
**Purpose:** Async event publishing

**Events Published:**
1. **VideoUploadCompleted**
   - Topic: `video-processing`
   - Payload: `{ videoID, userID, sourceFile, requestedQualities, extractAudio }`
   - Consumed by: Processing Worker Service

2. **ThumbnailUploaded**
   - Topic: `video-status`
   - Payload: `{ videoID, thumbnailFile }`
   - Consumed by: Media Service (for optimization)

3. **VideoDeleted**
   - Topic: `video-status`
   - Payload: `{ videoID, userID, files }`
   - Consumed by: Cleanup Service (deletes S3 files)

**Configuration:**
- Brokers: Comma-separated list
- Write timeout: 10 seconds
- Required acks: -1 (all replicas)

---

### User Service Client (`internal/client/user_client.go`)
**Purpose:** Fetch user metadata for videos

**Operations:**
1. `GetUserSummary(ctx, userID)` - Fetch username, avatar for video creator

**Caching:**
- In-memory cache with 5-minute TTL
- Reduces load on User Service
- Falls back gracefully on errors

---

### Middleware (`internal/middleware/auth_interceptor.go`)
**Purpose:** Request authentication

**Flow:**
1. Extracts `Authorization` header
2. Validates JWT token (via User Service or local validation)
3. Sets `user_id` in request context
4. Allows public endpoints without auth

---

## 🗄️ Database Schema

### Tables

#### videos
```sql
CREATE TABLE videos (
    id UUID PRIMARY KEY,
    user_id UUID NOT NULL,
    description TEXT,
    status VARCHAR(20) DEFAULT 'pending',
    visibility VARCHAR(20) DEFAULT 'public',
    duration_ms INTEGER,
    sound_id UUID REFERENCES sounds(id),
    sound_start_ms INTEGER,
    location_lat DOUBLE PRECISION,
    location_lng DOUBLE PRECISION,
    place_name VARCHAR(255),
    place_id VARCHAR(100),
    view_count BIGINT DEFAULT 0,
    like_count BIGINT DEFAULT 0,
    comment_count BIGINT DEFAULT 0,
    share_count BIGINT DEFAULT 0,
    save_count BIGINT DEFAULT 0,
    published_at TIMESTAMP WITH TIME ZONE,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);

-- Indexes
CREATE INDEX idx_videos_user_id ON videos(user_id);
CREATE INDEX idx_videos_status ON videos(status);
CREATE INDEX idx_videos_visibility ON videos(visibility);
CREATE INDEX idx_videos_created_at ON videos(created_at DESC);
CREATE INDEX idx_videos_location ON videos(location_lat, location_lng);
CREATE INDEX idx_videos_description_search ON videos USING gin(to_tsvector('english', description));
```

#### video_files
```sql
CREATE TABLE video_files (
    id UUID PRIMARY KEY,
    video_id UUID NOT NULL REFERENCES videos(id) ON DELETE CASCADE,
    file_type VARCHAR(20) NOT NULL,
    quality VARCHAR(20),
    s3_bucket VARCHAR(100) NOT NULL,
    s3_key VARCHAR(500) NOT NULL,
    file_size BIGINT,
    mime_type VARCHAR(100),
    width INTEGER,
    height INTEGER,
    bitrate BIGINT,
    processing_status VARCHAR(20) DEFAULT 'pending',
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);

CREATE UNIQUE INDEX idx_video_files_unique_quality ON video_files(video_id, file_type, quality);
```

#### sounds
```sql
CREATE TABLE sounds (
    id UUID PRIMARY KEY,
    title VARCHAR(255) NOT NULL,
    artist VARCHAR(255),
    original_video_id UUID REFERENCES videos(id),
    s3_bucket VARCHAR(100) NOT NULL,
    s3_key VARCHAR(500) NOT NULL,
    duration_ms INTEGER,
    use_count BIGINT DEFAULT 0,
    is_original BOOLEAN DEFAULT true,
    cover_url TEXT,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);

CREATE INDEX idx_sounds_use_count ON sounds(use_count DESC);
```

#### hashtags
```sql
CREATE TABLE hashtags (
    id UUID PRIMARY KEY,
    name VARCHAR(100) NOT NULL UNIQUE,
    use_count BIGINT DEFAULT 0,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);

CREATE INDEX idx_hashtags_use_count ON hashtags(use_count DESC);
```

#### video_hashtags
```sql
CREATE TABLE video_hashtags (
    video_id UUID NOT NULL REFERENCES videos(id) ON DELETE CASCADE,
    hashtag_id UUID NOT NULL REFERENCES hashtags(id) ON DELETE CASCADE,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    PRIMARY KEY (video_id, hashtag_id)
);

-- Triggers automatically increment/decrement hashtag.use_count
```

#### video_mentions
```sql
CREATE TABLE video_mentions (
    video_id UUID NOT NULL REFERENCES videos(id) ON DELETE CASCADE,
    mentioned_user_id UUID NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    PRIMARY KEY (video_id, mentioned_user_id)
);
```

#### upload_sessions
```sql
CREATE TABLE upload_sessions (
    id UUID PRIMARY KEY,
    video_id UUID NOT NULL REFERENCES videos(id) ON DELETE CASCADE,
    upload_id VARCHAR(500) NOT NULL,
    s3_bucket VARCHAR(100) NOT NULL,
    s3_key VARCHAR(500) NOT NULL,
    file_size BIGINT NOT NULL,
    content_type VARCHAR(100) NOT NULL,
    total_parts INTEGER,
    completed_parts INTEGER DEFAULT 0,
    status VARCHAR(20) DEFAULT 'pending',
    expires_at TIMESTAMP WITH TIME ZONE NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);
```

### Database Triggers

#### Hashtag Use Count
```sql
-- Automatically increments when video_hashtag is created
CREATE TRIGGER trigger_increment_hashtag_count
    AFTER INSERT ON video_hashtags
    FOR EACH ROW EXECUTE FUNCTION increment_hashtag_use_count();

-- Automatically decrements when video_hashtag is deleted
CREATE TRIGGER trigger_decrement_hashtag_count
    AFTER DELETE ON video_hashtags
    FOR EACH ROW EXECUTE FUNCTION decrement_hashtag_use_count();
```

#### Sound Use Count
```sql
-- Increments when video with sound is created
CREATE TRIGGER trigger_increment_sound_count
    AFTER INSERT ON videos
    FOR EACH ROW EXECUTE FUNCTION increment_sound_use_count();

-- Decrements when video sound is changed/removed
CREATE TRIGGER trigger_update_sound_count
    AFTER UPDATE OF sound_id ON videos
    FOR EACH ROW EXECUTE FUNCTION decrement_sound_use_count();
```

---

## 🔌 External Dependencies

### 1. AWS S3 (or S3-Compatible Storage)
**Purpose:** Video and thumbnail storage

**Buckets:**
- `vihi-videos`: Raw and transcoded videos
- `vihi-thumbnails`: Video thumbnails
- `vihi-sounds`: Audio tracks

**S3 Key Structure:**
```
videos/
  {video_id}/
    source/
      original.mp4
    1080p/
      video.mp4
    720p/
      video.mp4
    480p/
      video.mp4
    hls/
      playlist.m3u8
      segment_001.ts

thumbnails/
  {video_id}/
    thumbnail.jpg

sounds/
  {sound_id}/
    audio.mp3
```

**Configuration:**
```env
S3_ENDPOINT=               # Leave empty for AWS, set for MinIO
S3_REGION=us-east-1
S3_ACCESS_KEY_ID=
S3_SECRET_ACCESS_KEY=
S3_VIDEO_BUCKET=vihi-videos
S3_THUMBNAIL_BUCKET=vihi-thumbnails
S3_SOUND_BUCKET=vihi-sounds
S3_USE_PATH_STYLE=false   # true for MinIO
S3_UPLOAD_EXPIRY=15m
S3_MULTIPART_SIZE=100MB   # Files larger trigger multipart
```

---

### 2. Apache Kafka
**Purpose:** Asynchronous event processing

**Topics:**
1. **video-processing**
   - VideoUploadCompleted events
   - Consumed by: Processing Worker
   - Partitions: By video_id for ordering

2. **video-status**
   - ThumbnailUploaded events
   - VideoDeleted events
   - Consumed by: Media Service, Cleanup Service

**Configuration:**
```env
KAFKA_BROKERS=localhost:9092
KAFKA_PROCESSING_TOPIC=video-processing
KAFKA_STATUS_TOPIC=video-status
KAFKA_WRITE_TIMEOUT=10s
KAFKA_REQUIRED_ACKS=-1
```

---

### 3. PostgreSQL
**Purpose:** Primary data store

**Configuration:**
```env
DATABASE_URL=postgres://user:pass@localhost:5432/vihi_video?sslmode=disable
DB_MAX_OPEN_CONNS=25
DB_MAX_IDLE_CONNS=25
DB_CONN_MAX_LIFETIME=5m
```

**Extensions:**
- Full-text search (tsvector, GIN indexes)
- Spatial queries (lat/lng indexing)
- Triggers for auto-incrementing counters

---

### 4. Redis
**Purpose:** Caching and rate limiting

**Use Cases:**
1. **View Count Deduplication**
   - Key: `view:{video_id}:{viewer_id}`
   - TTL: 24 hours
   - Prevents duplicate view counts

2. **User Info Caching**
   - Key: `user:{user_id}`
   - TTL: 5 minutes
   - Reduces User Service calls

3. **Rate Limiting** (in Gateway)
   - Key: `ratelimit:{user_id}`

**Configuration:**
```env
REDIS_URL=localhost:6379
REDIS_PASSWORD=
REDIS_DB=0
```

---

### 5. User Service
**Purpose:** User authentication and profile data

**API Used:**
- `GetUserSummary(user_id)` → `{ id, username, avatar_url }`

**Integration:**
- HTTP client with 5-second timeout
- In-memory caching with 5-minute TTL
- Graceful degradation on errors

**Configuration:**
```env
USER_SERVICE_URL=http://localhost:8001
USER_SERVICE_TIMEOUT=5s
USER_SERVICE_CACHE_TTL=5m
```

---

### 6. Processing Worker (Separate Service)
**Purpose:** Video transcoding and processing

**Consumes:**
- `VideoUploadCompletedEvent` from Kafka

**Operations:**
1. Downloads source video from S3
2. Transcodes to 1080p, 720p, 480p
3. Extracts audio for Sound library
4. Generates HLS playlist
5. Uploads processed files to S3
6. Creates video_file records
7. Updates video status to `ready`

**Not part of video-service codebase** - separate microservice

---

## 🔐 Security & Permissions

### Video Access Control

**Public Videos:**
- Viewable by anyone (authenticated or not)
- Returned in search and discovery APIs
- Included in user profile listings

**Private Videos:**
- Only viewable by owner
- Not returned in public listings
- Require authentication to access
- `GetVideo`, `GetPlaybackURLs` enforce ownership check

**Implementation:**
```go
func (v *Video) CanBeViewedBy(userID *uuid.UUID) bool {
    if v.IsPublic() {
        return true
    }
    if userID != nil && *userID == v.UserID {
        return true
    }
    return false
}
```

---

### Upload Security

**Presigned URL Benefits:**
1. Client uploads directly to S3 (no proxy through server)
2. Reduces server bandwidth and CPU
3. Presigned URLs expire after 15 minutes
4. Ownership verified on ConfirmUpload

**File Validation:**
- Content type whitelist: `video/mp4`, `video/webm`, `video/quicktime`, `video/x-m4v`
- Max size: 500MB (configurable)
- ETag verification on confirm

---

## 📈 Performance Considerations

### Database Indexing
- **User videos**: `(user_id, visibility)` composite index
- **Location queries**: Spatial index on `(location_lat, location_lng)`
- **Full-text search**: GIN index on `to_tsvector(description)`
- **Hashtag lookup**: Unique index on normalized name
- **Trending**: Descending index on `use_count`

### Caching Strategy
1. **User info**: 5-minute in-memory cache
2. **View counts**: Redis-based deduplication
3. **Video files**: Database query optimization with joins

### Pagination
- Default: 20 items per page
- Max: 100 items per page
- Offset-based (consider cursor-based for scale)

---

## 🚀 Deployment Configuration

### Environment Variables

```bash
# Server
SERVER_PORT=8002
SERVER_HOST=0.0.0.0
SERVER_READ_TIMEOUT=30s
SERVER_WRITE_TIMEOUT=30s
SERVER_SHUTDOWN_TIMEOUT=15s
SERVER_ENABLE_REFLECTION=true

# Database
DATABASE_URL=postgres://vihi:vihi123@localhost:5432/vihi_video?sslmode=disable
DB_MAX_OPEN_CONNS=25
DB_MAX_IDLE_CONNS=25
DB_CONN_MAX_LIFETIME=5m

# Redis
REDIS_URL=localhost:6379
REDIS_PASSWORD=
REDIS_DB=0

# S3
S3_ENDPOINT=
S3_REGION=us-east-1
S3_ACCESS_KEY_ID=
S3_SECRET_ACCESS_KEY=
S3_VIDEO_BUCKET=vihi-videos
S3_THUMBNAIL_BUCKET=vihi-thumbnails
S3_SOUND_BUCKET=vihi-sounds
S3_USE_PATH_STYLE=false
S3_UPLOAD_EXPIRY=15m
S3_MULTIPART_SIZE=100MB

# Kafka
KAFKA_BROKERS=localhost:9092
KAFKA_PROCESSING_TOPIC=video-processing
KAFKA_STATUS_TOPIC=video-status
KAFKA_WRITE_TIMEOUT=10s
KAFKA_REQUIRED_ACKS=-1

# Service Limits
MAX_VIDEO_SIZE=500MB
MAX_THUMBNAIL_SIZE=5MB
DEFAULT_PAGE_SIZE=20
MAX_PAGE_SIZE=100
TRENDING_SOUNDS_MIN=10

# User Service
USER_SERVICE_URL=http://localhost:8001
USER_SERVICE_TIMEOUT=5s
USER_SERVICE_CACHE_TTL=5m
```

---

## 🐛 Error Handling

### Error Types

**Client Errors (4xx):**
- `ErrInvalidContentType`: Unsupported video/image format
- `ErrFileTooLarge`: Exceeds size limits
- `ErrVideoNotFound`: Video doesn't exist
- `ErrVideoAccessDenied`: Permission denied
- `ErrUploadNotFound`: Upload session not found
- `ErrUploadExpired`: Presigned URL expired
- `ErrUploadAlreadyConfirmed`: Already confirmed
- `ErrVideoNotReady`: Still processing

**Server Errors (5xx):**
- Database connection failures
- S3 operation failures
- Kafka publish failures (non-blocking)

### Error Responses

All errors follow ConnectRPC error codes:
- `InvalidArgument`: Bad input
- `NotFound`: Resource doesn't exist
- `PermissionDenied`: Access denied
- `FailedPrecondition`: Invalid state transition
- `Internal`: Server error

---

## 📊 Monitoring & Observability

### Logging
- Structured JSON logging via `slog`
- Log levels: INFO, WARN, ERROR
- Request tracing with context

### Health Checks
- `/health`: Basic liveness check
- `/ready`: Readiness check (verifies DB connection)

### Metrics (Recommended)
- Upload success rate
- Processing duration
- Video views per second
- S3 upload latency
- Kafka publish latency

---

## 🔮 Future Enhancements

### Not Yet Implemented
1. ❌ HLS streaming support (mentioned in proto, not in service)
2. ❌ Preview GIF generation
3. ❌ View count deduplication (Redis-based)
4. ❌ Like/Comment/Share/Save functionality (counts exist, APIs don't)
5. ❌ Video analytics and insights
6. ❌ Recommendation engine integration
7. ❌ Content moderation hooks
8. ❌ DRM/encryption support
9. ❌ Live streaming

---

## 📝 Summary

The VIHI Video Service is a **production-ready microservice** for video management with:

✅ **Scalable upload architecture** using presigned URLs
✅ **Async processing** via Kafka
✅ **Multi-quality transcoding** orchestration
✅ **Hashtag and location-based discovery**
✅ **Sound library** for reusable audio
✅ **Comprehensive CRUD** operations
✅ **Privacy controls** (public/private)
✅ **Integration** with User Service

**Total API Endpoints:** 24 RPC methods
**Primary Protocol:** ConnectRPC (REST/gRPC compatible)
**Main Technologies:** Go, PostgreSQL, S3, Kafka, Redis

---

**Generated:** 2026-01-10
**Version:** 1.0
**Service Port:** 8002
