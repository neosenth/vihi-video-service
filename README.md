# vihi-video-service

Video management service for the Vihi short video platform. Handles video uploads, metadata, sounds/audio, and discovery features.

## Features

- **Video Upload**
  - Direct S3 upload with presigned URLs (recommended)
  - Multipart upload support for large files (>100MB)
  - Fallback server-proxied upload
  - Custom thumbnail upload

- **Video Management**
  - CRUD operations for videos
  - Public/Private visibility settings
  - Location tagging with geo-search
  - Hashtag support with trending

- **Sounds/Audio**
  - Reusable audio tracks across videos
  - Trending sounds discovery
  - Sound search

- **Processing Integration**
  - NATS events for video processing pipeline
  - Processing status tracking
  - Multiple quality outputs (1080p, 720p, 480p)

## Architecture

```
┌─────────────┐     ┌─────────────────┐     ┌─────────────┐
│   Gateway   │────▶│  Video Service  │────▶│  PostgreSQL │
│   (8080)    │     │     (8002)      │     │ (vihi_video_db)│
└─────────────┘     └─────────────────┘     └─────────────┘
                            │
            ┌───────────────┼───────────────┐
            ▼               ▼               ▼
      ┌──────────┐   ┌──────────┐   ┌──────────────┐
      │   S3     │   │  Redis   │   │ User Service │
      │ (MinIO)  │   │ (Cache)  │   │   (8001)     │
      └──────────┘   └──────────┘   └──────────────┘
            │
            ▼
      ┌──────────┐
      │  NATS    │───▶ Media Service (processing)
      └──────────┘
```

## Prerequisites

- Go 1.25+
- PostgreSQL 15+
- Redis 7+
- NATS
- MinIO or AWS S3
- golang-migrate CLI

## Quick Start

### 1. Setup Environment

```bash
# Copy environment file
cp env.example .env

# Edit .env with your configuration
```

### 2. Setup Database

```bash
# Create database (if not using docker-compose init script)
docker exec -it vihi-postgres psql -U vihi -c "CREATE DATABASE vihi_video_db;"

# Run migrations
make migrate-up
```

### 3. Setup S3 Buckets (MinIO)

```bash
# Access MinIO console at http://localhost:9001
# Create buckets: vihi-videos, vihi-thumbnails, vihi-sounds
```

### 4. Run the Service

```bash
# Development with hot reload
make dev

# Or build and run
make run
```

## Configuration

| Variable | Description | Default |
|----------|-------------|---------|
| `SERVER_PORT` | Server port | `8002` |
| `DATABASE_URL` | PostgreSQL connection string | `postgres://vihi:vihi123@localhost:5432/vihi_video_db?sslmode=disable` |
| `REDIS_URL` | Redis address | `localhost:6379` |
| `S3_ENDPOINT` | S3/MinIO endpoint | `http://localhost:9000` |
| `S3_ACCESS_KEY_ID` | S3 access key | - |
| `S3_SECRET_ACCESS_KEY` | S3 secret key | - |
| `S3_VIDEO_BUCKET` | Bucket for videos | `vihi-videos` |
| `S3_THUMBNAIL_BUCKET` | Bucket for thumbnails | `vihi-thumbnails` |
| `S3_SOUND_BUCKET` | Bucket for sounds | `vihi-sounds` |
| `NATS_SERVERS` | NATS server URLs | `nats://localhost:4222` |
| `USER_SERVICE_URL` | User service URL | `http://localhost:8001` |
| `MAX_VIDEO_SIZE` | Max video size in bytes | `524288000` (500MB) |
| `MAX_THUMBNAIL_SIZE` | Max thumbnail size | `5242880` (5MB) |

## API Endpoints

### Upload Flow (Presigned URL)

```
POST /video.v1.VideoService/InitiateUpload
POST /video.v1.VideoService/ConfirmUpload
POST /video.v1.VideoService/CancelUpload
```

### Direct Upload (Fallback)

```
POST /video.v1.VideoService/UploadVideoDirect
```

### Thumbnail Upload

```
POST /video.v1.VideoService/InitiateThumbnailUpload
POST /video.v1.VideoService/ConfirmThumbnailUpload
POST /video.v1.VideoService/UploadThumbnailDirect
```

### Video CRUD

```
POST /video.v1.VideoService/GetVideo
POST /video.v1.VideoService/UpdateVideo
POST /video.v1.VideoService/DeleteVideo
POST /video.v1.VideoService/GetUserVideos
POST /video.v1.VideoService/ListVideos
```

### Discovery

```
POST /video.v1.VideoService/GetVideosByHashtag
POST /video.v1.VideoService/GetVideosByLocation
POST /video.v1.VideoService/SearchVideos
```

### Sounds

```
POST /video.v1.VideoService/GetSound
POST /video.v1.VideoService/GetVideosBySound
POST /video.v1.VideoService/GetTrendingSounds
POST /video.v1.VideoService/SearchSounds
```

### Processing & Playback

```
POST /video.v1.VideoService/GetProcessingStatus
POST /video.v1.VideoService/GetPlaybackURLs
POST /video.v1.VideoService/GetVideoStats
POST /video.v1.VideoService/IncrementViewCount
```

## Upload Flow

### Primary: Direct S3 Upload

```
1. Client → InitiateUpload(filename, size, content_type, metadata)
2. Server → Returns presigned S3 URL + video_id
3. Client → PUT to S3 presigned URL
4. Client → ConfirmUpload(video_id, etag)
5. Server → Publishes NATS event for processing
```

### Fallback: Server-Proxied Upload

```
1. Client → UploadVideoDirect(video_data, metadata)
2. Server → Uploads to S3, creates record
3. Server → Publishes NATS event for processing
```

## Makefile Commands

```bash
make help              # Show all commands

# Build & Run
make build             # Build binary
make run               # Build and run
make dev               # Run with hot reload

# Dependencies
make update-sdk        # Update vihi-gen-go SDK
make tidy              # Tidy go modules

# Testing
make test              # Run tests
make test-cover        # Run tests with coverage

# Code Quality
make fmt               # Format code
make lint              # Run linter

# Migrations
make migrate-up        # Apply all migrations
make migrate-down      # Rollback last migration
make migrate-create NAME=xxx  # Create new migration
make migrate-status    # Show current version

# Docker
make docker-build      # Build Docker image
```

## Database Schema

### Tables

- `videos` - Core video metadata
- `video_files` - S3 file references (source, transcoded, thumbnails)
- `sounds` - Reusable audio tracks
- `hashtags` - Hashtag definitions
- `video_hashtags` - Video-hashtag associations
- `video_mentions` - User mentions in videos
- `upload_sessions` - Multipart upload tracking

## NATS Events

### Published Topics

**`video-processing`**
- `video.upload.completed` - Video uploaded, ready for processing
- `video.deleted` - Video deleted, cleanup files
- `thumbnail.upload.completed` - Custom thumbnail uploaded

**`video-status`**
- `video.processing.status` - Processing progress updates

## Project Structure

```
vihi-video-service/
├── cmd/server/main.go          # Entry point
├── internal/
│   ├── client/                 # External service clients
│   │   └── user_client.go      # User service client
│   ├── config/config.go        # Configuration
│   ├── handler/video.go        # Connect-RPC handlers
│   ├── middleware/             # Interceptors
│   ├── models/                 # Data models
│   ├── repository/             # Database access
│   └── service/video.go        # Business logic
├── pkg/
│   ├── s3/client.go            # S3 operations
│   ├── nats/publisher.go       # NATS publishing
│   └── errutil/errors.go       # Error utilities
├── migrations/                 # SQL migrations
├── Dockerfile
├── Makefile
└── env.example
```

## Health Checks

- `GET /health` - Liveness probe
- `GET /ready` - Readiness probe (checks DB connection)

## Development

### Adding a New Migration

```bash
make migrate-create NAME=add_new_feature
# Edit migrations/xxx_add_new_feature.up.sql
# Edit migrations/xxx_add_new_feature.down.sql
make migrate-up
```

### Updating Proto Definitions

1. Edit `vihi-proto-registry/proto/video/v1/video.proto`
2. Regenerate Go code (in proto-registry)
3. Update SDK: `make update-sdk`

## License

Proprietary - Neosenth

