package main

import (
	"context"
	"fmt"
	"log"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"connectrpc.com/connect"
	"connectrpc.com/grpcreflect"
	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"
	"github.com/redis/go-redis/v9"
	"golang.org/x/net/http2"
	"golang.org/x/net/http2/h2c"

	"vihi-video-service/internal/client"
	"vihi-video-service/internal/config"
	"vihi-video-service/internal/handler"
	"vihi-video-service/internal/middleware"
	"vihi-video-service/internal/repository"
	"vihi-video-service/internal/service"
	"vihi-video-service/pkg/distributed"
	natspkg "vihi-video-service/pkg/nats"
	"vihi-video-service/pkg/s3"

	"git.xsenth.com/neosenth/vihi-gen-go/video/v1/videov1connect"
)

func main() {
	// Initialize structured logger
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))
	slog.SetDefault(logger)

	// Load configuration
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("Failed to load configuration: %v", err)
	}

	logger.Info("Starting vihi-video-service",
		"port", cfg.Server.Port,
		"host", cfg.Server.Host,
	)

	// Initialize database connection
	db, err := initDatabase(cfg)
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}
	defer db.Close()
	logger.Info("Connected to database")

	// Initialize Redis client
	var redisClient *redis.Client
	if cfg.Redis.Mode == "sentinel" {
		// Sentinel mode
		failoverOpts := &redis.FailoverOptions{
			MasterName:    cfg.Redis.MasterName,
			SentinelAddrs: cfg.Redis.SentinelAddrs,
			Password:      cfg.Redis.Password,
			DB:            cfg.Redis.DB,
		}
		if cfg.Redis.SentinelPassword != "" {
			failoverOpts.SentinelPassword = cfg.Redis.SentinelPassword
		}
		redisClient = redis.NewFailoverClient(failoverOpts)
		logger.Info("Initialized Redis client in sentinel mode",
			"master", cfg.Redis.MasterName,
			"sentinels", cfg.Redis.SentinelAddrs)
	} else {
		// Standalone mode
		redisClient = redis.NewClient(&redis.Options{
			Addr:     cfg.GetRedisAddr(),
			Password: cfg.Redis.Password,
			DB:       cfg.Redis.DB,
		})
		logger.Info("Initialized Redis client in standalone mode", "addr", cfg.GetRedisAddr())
	}
	defer redisClient.Close()

	// Verify Redis connection
	if err := redisClient.Ping(context.Background()).Err(); err != nil {
		logger.Warn("Failed to connect to Redis, continuing without caching", "error", err)
	} else {
		logger.Info("Connected to Redis")
	}

	// Initialize S3 client
	s3Client, err := s3.NewClient(s3.ClientConfig{
		Endpoint:        cfg.S3.Endpoint,
		Region:          cfg.S3.Region,
		AccessKeyID:     cfg.S3.AccessKeyID,
		SecretAccessKey: cfg.S3.SecretAccessKey,
		MediaBucket:     cfg.S3.MediaBucket,
		VideoInputBucket: cfg.S3.VideoInputBucket,
		UsePathStyle:    cfg.S3.UsePathStyle,
		UploadExpiry:    cfg.S3.UploadExpiry,
		MultipartSize:   cfg.S3.MultipartSize,
	})
	if err != nil {
		log.Fatalf("Failed to initialize S3 client: %v", err)
	}
	logger.Info("Initialized S3 client")

	// Initialize NATS publisher
	natsPublisher, err := natspkg.NewPublisher(natspkg.PublisherConfig{
		Servers:           cfg.NATS.Servers,
		AuthToken:         cfg.NATS.AuthToken,
		ProcessingSubject: cfg.NATS.ProcessingSubject,
		StatusSubject:     cfg.NATS.StatusSubject,
		WriteTimeout:      cfg.NATS.WriteTimeout,
		RequiredAcks:      cfg.NATS.RequiredAcks,
	})
	if err != nil {
		log.Fatalf("Failed to initialize NATS publisher: %v", err)
	}
	defer natsPublisher.Close()
	logger.Info("Initialized NATS publisher")

	// Initialize User Service client
	userClient := client.NewUserClient(client.UserClientConfig{
		BaseURL:     cfg.UserService.URL,
		Timeout:     cfg.UserService.Timeout,
		CacheTTL:    cfg.UserService.CacheTTL,
		ServiceName: cfg.Service.ServiceName,
	})
	logger.Info("Initialized User Service client", "url", cfg.UserService.URL)

	// Initialize Job Service client for reservation validation
	jobClient := client.NewJobClient(client.JobClientConfig{
		BaseURL:     cfg.JobService.URL,
		Timeout:     cfg.JobService.Timeout,
		ServiceName: cfg.Service.ServiceName,
	})
	logger.Info("Initialized Job Service client", "url", cfg.JobService.URL)

	// Initialize repositories
	videoRepo := repository.NewVideoRepository(db)
	videoFileRepo := repository.NewVideoFileRepository(db)
	uploadSessionRepo := repository.NewUploadSessionRepository(db)
	soundRepo := repository.NewSoundRepository(db)
	hashtagRepo := repository.NewHashtagRepository(db)
	videoHashtagRepo := repository.NewVideoHashtagRepository(db)
	videoMentionRepo := repository.NewVideoMentionRepository(db)

	// Initialize service
	videoService := service.NewVideoService(
		service.Config{
			MaxVideoSize:      cfg.Service.MaxVideoSize,
			MaxThumbnailSize:  cfg.Service.MaxThumbnailSize,
			DefaultPageSize:   cfg.Service.DefaultPageSize,
			MaxPageSize:       cfg.Service.MaxPageSize,
			TrendingSoundsMin: cfg.Service.TrendingSoundsMin,
			RedisKeyPrefix:    cfg.Redis.KeyPrefix,
			MediaAuthSecret:   cfg.Service.MediaAuthSecret,
			MediaCDNDomain:    cfg.Service.MediaCDNDomain,
			MediaCookieDomain: cfg.Service.MediaCookieDomain,
			RequireJobPostReservation: cfg.Service.RequireJobPostReservation,
		},
		s3Client,
		natsPublisher,
		redisClient,
		userClient,
		jobClient,
		videoRepo,
		videoFileRepo,
		uploadSessionRepo,
		soundRepo,
		hashtagRepo,
		videoHashtagRepo,
		videoMentionRepo,
	)

	// Initialize handler
	videoHandler := handler.NewVideoServiceHandler(videoService)
	internalVideoHandler := handler.NewInternalVideoServiceHandler(videoService)

	// Create interceptors
	interceptors := connect.WithInterceptors(
		middleware.NewAuthInterceptor(cfg),
	)

	// Create HTTP mux
	mux := http.NewServeMux()

	// Register video service
	path, h := videov1connect.NewVideoServiceHandler(videoHandler, interceptors)
	mux.Handle(path, h)

	// Register internal video service (for service-to-service communication)
	internalPath, internalH := videov1connect.NewInternalVideoServiceHandler(internalVideoHandler, interceptors)
	mux.Handle(internalPath, internalH)

	// Register gRPC reflection if enabled
	if cfg.Server.EnableReflection {
		reflector := grpcreflect.NewStaticReflector(
			"video.v1.VideoService",
		)
		mux.Handle(grpcreflect.NewHandlerV1(reflector))
		mux.Handle(grpcreflect.NewHandlerV1Alpha(reflector))
		logger.Info("gRPC reflection enabled")
	}

	// Health check endpoint
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK"))
	})

	// Ready check endpoint
	mux.HandleFunc("/ready", func(w http.ResponseWriter, r *http.Request) {
		// Check database connection
		if err := db.Ping(); err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			w.Write([]byte("Database not ready"))
			return
		}
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("Ready"))
	})

	// Create HTTP server with h2c for HTTP/2 without TLS
	server := &http.Server{
		Addr:    cfg.GetServerAddr(),
		Handler: h2c.NewHandler(mux, &http2.Server{}),
	}

	// Initialize distributed lock for search index refresh
	distLock := distributed.NewLock(redisClient, cfg.Redis.KeyPrefix)

	// Start background search index refresh goroutine
	var searchIndexTicker *time.Ticker
	searchIndexDone := make(chan struct{})
	if cfg.Service.SearchIndexRefreshEnabled {
		searchIndexTicker = time.NewTicker(cfg.Service.SearchIndexRefreshInterval)
		go func() {
			logger.Info("Search index refresh background task started",
				"interval", cfg.Service.SearchIndexRefreshInterval,
				"lockTTL", cfg.Service.SearchIndexLockTTL)

			for {
				select {
				case <-searchIndexDone:
					logger.Info("Search index refresh background task stopped")
					return
				case <-searchIndexTicker.C:
					refreshCtx, refreshCancel := context.WithTimeout(context.Background(), cfg.Service.SearchIndexLockTTL)

					// Try to acquire distributed lock
					acquired, err := distLock.Acquire(refreshCtx, "search-index-refresh", cfg.Service.SearchIndexLockTTL)
					if err != nil {
						logger.Error("Failed to acquire search index refresh lock", "error", err)
						refreshCancel()
						continue
					}

					if !acquired {
						logger.Debug("Search index refresh skipped - another instance is running")
						refreshCancel()
						continue
					}

					// Execute the refresh
					logger.Info("Starting search index refresh")
					startTime := time.Now()

					if err := videoRepo.RefreshSearchIndex(refreshCtx); err != nil {
						logger.Error("Failed to refresh search index", "error", err)
					} else {
						logger.Info("Search index refreshed successfully",
							"duration", time.Since(startTime))
					}

					// Release the lock
					if err := distLock.Release(refreshCtx, "search-index-refresh"); err != nil {
						logger.Error("Failed to release search index refresh lock", "error", err)
					}

					refreshCancel()
				}
			}
		}()
	} else {
		logger.Info("Search index refresh is disabled")
	}

	// Start server in goroutine
	go func() {
		logger.Info("Server listening", "addr", cfg.GetServerAddr())
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Failed to start server: %v", err)
		}
	}()

	// Wait for interrupt signal
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	logger.Info("Shutting down server...")

	// Stop search index refresh ticker
	if searchIndexTicker != nil {
		searchIndexTicker.Stop()
		close(searchIndexDone)
	}

	// Graceful shutdown
	ctx, cancel := context.WithTimeout(context.Background(), cfg.Server.ShutdownTimeout)
	defer cancel()

	if err := server.Shutdown(ctx); err != nil {
		logger.Error("Server forced to shutdown", "error", err)
	}

	logger.Info("Server stopped")
}

func initDatabase(cfg *config.Config) (*sqlx.DB, error) {
	db, err := sqlx.Connect("postgres", cfg.GetDatabaseURL())
	if err != nil {
		return nil, fmt.Errorf("failed to connect to database: %w", err)
	}

	// Configure connection pool
	db.SetMaxOpenConns(cfg.Database.MaxOpenConns)
	db.SetMaxIdleConns(cfg.Database.MaxIdleConns)
	db.SetConnMaxLifetime(cfg.Database.ConnMaxLifetime)

	// Verify connection
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := db.PingContext(ctx); err != nil {
		return nil, fmt.Errorf("failed to ping database: %w", err)
	}

	return db, nil
}
