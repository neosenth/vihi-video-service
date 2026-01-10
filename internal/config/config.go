package config

import (
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

// Config holds the application configuration
type Config struct {
	Server      ServerConfig
	Database    DatabaseConfig
	Redis       RedisConfig
	S3          S3Config
	Kafka       KafkaConfig
	Service     ServiceConfig
	UserService UserServiceConfig
}

// ServerConfig holds server-related configuration
type ServerConfig struct {
	Port             int
	Host             string
	ReadTimeout      time.Duration
	WriteTimeout     time.Duration
	ShutdownTimeout  time.Duration
	EnableReflection bool
}

// DatabaseConfig holds database-related configuration
type DatabaseConfig struct {
	URL             string
	MaxOpenConns    int
	MaxIdleConns    int
	ConnMaxLifetime time.Duration
}

// RedisConfig holds Redis-related configuration
type RedisConfig struct {
	URL      string
	Password string
	DB       int
}

// S3Config holds S3-related configuration
type S3Config struct {
	Endpoint        string
	Region          string
	AccessKeyID     string
	SecretAccessKey string
	VideoBucket     string
	ThumbnailBucket string
	SoundBucket     string
	UsePathStyle    bool
	UploadExpiry    time.Duration
	MultipartSize   int64
}

// KafkaConfig holds Kafka-related configuration
type KafkaConfig struct {
	Brokers         []string
	ProcessingTopic string
	StatusTopic     string
	WriteTimeout    time.Duration
	RequiredAcks    int
}

// ServiceConfig holds service-specific configuration
type ServiceConfig struct {
	MaxVideoSize      int64
	MaxThumbnailSize  int64
	DefaultPageSize   int
	MaxPageSize       int
	TrendingSoundsMin int64
}

// UserServiceConfig holds User Service client configuration
type UserServiceConfig struct {
	URL      string
	Timeout  time.Duration
	CacheTTL time.Duration
}

// Load loads configuration from environment variables
func Load() (*Config, error) {
	// Load .env file if it exists (like user-service and gateway)
	if err := godotenv.Load(); err != nil {
		log.Println("No .env file found, relying on environment variables")
	}

	cfg := &Config{
		Server: ServerConfig{
			Port:             getEnvInt("SERVER_PORT", 8002),
			Host:             getEnv("SERVER_HOST", "0.0.0.0"),
			ReadTimeout:      getEnvDuration("SERVER_READ_TIMEOUT", 30*time.Second),
			WriteTimeout:     getEnvDuration("SERVER_WRITE_TIMEOUT", 30*time.Second),
			ShutdownTimeout:  getEnvDuration("SERVER_SHUTDOWN_TIMEOUT", 15*time.Second),
			EnableReflection: getEnvBool("SERVER_ENABLE_REFLECTION", true),
		},
		Database: DatabaseConfig{
			URL:             getEnv("DATABASE_URL", "postgres://vihi:vihi123@localhost:5432/vihi_video?sslmode=disable"),
			MaxOpenConns:    getEnvInt("DB_MAX_OPEN_CONNS", 25),
			MaxIdleConns:    getEnvInt("DB_MAX_IDLE_CONNS", 25),
			ConnMaxLifetime: getEnvDuration("DB_CONN_MAX_LIFETIME", 5*time.Minute),
		},
		Redis: RedisConfig{
			URL:      getEnv("REDIS_URL", "localhost:6379"),
			Password: getEnv("REDIS_PASSWORD", ""),
			DB:       getEnvInt("REDIS_DB", 0),
		},
		S3: S3Config{
			Endpoint:        getEnv("S3_ENDPOINT", ""),
			Region:          getEnv("S3_REGION", "us-east-1"),
			AccessKeyID:     getEnv("S3_ACCESS_KEY_ID", ""),
			SecretAccessKey: getEnv("S3_SECRET_ACCESS_KEY", ""),
			VideoBucket:     getEnv("S3_VIDEO_BUCKET", "vihi-videos"),
			ThumbnailBucket: getEnv("S3_THUMBNAIL_BUCKET", "vihi-thumbnails"),
			SoundBucket:     getEnv("S3_SOUND_BUCKET", "vihi-sounds"),
			UsePathStyle:    getEnvBool("S3_USE_PATH_STYLE", false),
			UploadExpiry:    getEnvDuration("S3_UPLOAD_EXPIRY", 15*time.Minute),
			MultipartSize:   getEnvInt64("S3_MULTIPART_SIZE", 100*1024*1024),
		},
		Kafka: KafkaConfig{
			Brokers:         getEnvSlice("KAFKA_BROKERS", []string{"localhost:9092"}),
			ProcessingTopic: getEnv("KAFKA_PROCESSING_TOPIC", "video-processing"),
			StatusTopic:     getEnv("KAFKA_STATUS_TOPIC", "video-status"),
			WriteTimeout:    getEnvDuration("KAFKA_WRITE_TIMEOUT", 10*time.Second),
			RequiredAcks:    getEnvInt("KAFKA_REQUIRED_ACKS", -1),
		},
		Service: ServiceConfig{
			MaxVideoSize:      getEnvInt64("MAX_VIDEO_SIZE", 500*1024*1024),
			MaxThumbnailSize:  getEnvInt64("MAX_THUMBNAIL_SIZE", 5*1024*1024),
			DefaultPageSize:   getEnvInt("DEFAULT_PAGE_SIZE", 20),
			MaxPageSize:       getEnvInt("MAX_PAGE_SIZE", 100),
			TrendingSoundsMin: getEnvInt64("TRENDING_SOUNDS_MIN", 10),
		},
		UserService: UserServiceConfig{
			URL:      getEnv("USER_SERVICE_URL", "http://localhost:8001"),
			Timeout:  getEnvDuration("USER_SERVICE_TIMEOUT", 5*time.Second),
			CacheTTL: getEnvDuration("USER_SERVICE_CACHE_TTL", 5*time.Minute),
		},
	}

	// Validate required configuration
	if err := cfg.validate(); err != nil {
		return nil, err
	}

	return cfg, nil
}

// validate checks that required configuration values are set
func (c *Config) validate() error {
	// S3 Configuration
	if c.S3.AccessKeyID == "" {
		return fmt.Errorf("S3_ACCESS_KEY_ID is required")
	}
	if c.S3.SecretAccessKey == "" {
		return fmt.Errorf("S3_SECRET_ACCESS_KEY is required")
	}
	if c.S3.VideoBucket == "" {
		return fmt.Errorf("S3_VIDEO_BUCKET is required")
	}
	if c.S3.ThumbnailBucket == "" {
		return fmt.Errorf("S3_THUMBNAIL_BUCKET is required")
	}
	if c.S3.Region == "" {
		return fmt.Errorf("S3_REGION is required")
	}

	// Database Configuration
	if c.Database.URL == "" {
		return fmt.Errorf("DATABASE_URL is required")
	}
	if c.Database.MaxOpenConns <= 0 {
		return fmt.Errorf("DB_MAX_OPEN_CONNS must be positive")
	}
	if c.Database.MaxIdleConns <= 0 {
		return fmt.Errorf("DB_MAX_IDLE_CONNS must be positive")
	}

	// Kafka Configuration
	if len(c.Kafka.Brokers) == 0 {
		return fmt.Errorf("KAFKA_BROKERS is required")
	}
	if c.Kafka.ProcessingTopic == "" {
		return fmt.Errorf("KAFKA_PROCESSING_TOPIC is required")
	}
	if c.Kafka.StatusTopic == "" {
		return fmt.Errorf("KAFKA_STATUS_TOPIC is required")
	}

	// Server Configuration
	if c.Server.Port < 1 || c.Server.Port > 65535 {
		return fmt.Errorf("SERVER_PORT must be between 1-65535, got %d", c.Server.Port)
	}
	if c.Server.Host == "" {
		return fmt.Errorf("SERVER_HOST is required")
	}

	// Service Configuration
	if c.Service.MaxVideoSize <= 0 {
		return fmt.Errorf("MAX_VIDEO_SIZE must be positive")
	}
	if c.Service.MaxThumbnailSize <= 0 {
		return fmt.Errorf("MAX_THUMBNAIL_SIZE must be positive")
	}
	if c.Service.DefaultPageSize <= 0 {
		return fmt.Errorf("DEFAULT_PAGE_SIZE must be positive")
	}
	if c.Service.MaxPageSize <= 0 {
		return fmt.Errorf("MAX_PAGE_SIZE must be positive")
	}
	if c.Service.MaxPageSize < c.Service.DefaultPageSize {
		return fmt.Errorf("MAX_PAGE_SIZE must be >= DEFAULT_PAGE_SIZE")
	}

	// Redis Configuration
	if c.Redis.URL == "" {
		return fmt.Errorf("REDIS_URL is required")
	}

	// User Service Configuration
	if c.UserService.URL == "" {
		return fmt.Errorf("USER_SERVICE_URL is required")
	}

	return nil
}

// GetDatabaseURL returns the PostgreSQL connection string
func (c *Config) GetDatabaseURL() string {
	return c.Database.URL
}

// GetRedisAddr returns the Redis address
func (c *Config) GetRedisAddr() string {
	return c.Redis.URL
}

// GetServerAddr returns the server address
func (c *Config) GetServerAddr() string {
	return fmt.Sprintf("%s:%d", c.Server.Host, c.Server.Port)
}

// Helper functions

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func getEnvInt(key string, defaultValue int) int {
	if value := os.Getenv(key); value != "" {
		if intVal, err := strconv.Atoi(value); err == nil {
			return intVal
		}
	}
	return defaultValue
}

func getEnvInt64(key string, defaultValue int64) int64 {
	if value := os.Getenv(key); value != "" {
		if intVal, err := strconv.ParseInt(value, 10, 64); err == nil {
			return intVal
		}
	}
	return defaultValue
}

func getEnvBool(key string, defaultValue bool) bool {
	if value := os.Getenv(key); value != "" {
		if boolVal, err := strconv.ParseBool(value); err == nil {
			return boolVal
		}
	}
	return defaultValue
}

func getEnvDuration(key string, defaultValue time.Duration) time.Duration {
	if value := os.Getenv(key); value != "" {
		if duration, err := time.ParseDuration(value); err == nil {
			return duration
		}
	}
	return defaultValue
}

func getEnvSlice(key string, defaultValue []string) []string {
	if value := os.Getenv(key); value != "" {
		return strings.Split(value, ",")
	}
	return defaultValue
}
