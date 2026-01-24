package kafka

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/segmentio/kafka-go"
)

// PublisherConfig holds the Kafka publisher configuration
type PublisherConfig struct {
	Brokers         []string
	ProcessingTopic string
	StatusTopic     string
	WriteTimeout    time.Duration
	RequiredAcks    int
	MaxRetries      int
	BatchSize       int
	BatchTimeout    time.Duration
}

// Publisher handles publishing video processing events to Kafka
type Publisher struct {
	processingWriter *kafka.Writer
	statusWriter     *kafka.Writer
	processingTopic  string
	statusTopic      string
}

// NewPublisher creates a new Kafka publisher
func NewPublisher(cfg PublisherConfig) (*Publisher, error) {
	if len(cfg.Brokers) == 0 {
		return nil, fmt.Errorf("no Kafka brokers configured")
	}

	// Ensure topics exist
	topics := []string{cfg.ProcessingTopic, cfg.StatusTopic}
	if err := ensureTopics(cfg.Brokers, topics); err != nil {
		return nil, fmt.Errorf("failed to ensure topics: %w", err)
	}

	writeTimeout := cfg.WriteTimeout
	if writeTimeout == 0 {
		writeTimeout = 10 * time.Second
	}

	batchSize := cfg.BatchSize
	if batchSize == 0 {
		batchSize = 100
	}

	batchTimeout := cfg.BatchTimeout
	if batchTimeout == 0 {
		batchTimeout = 100 * time.Millisecond
	}

	requiredAcks := kafka.RequireAll
	if cfg.RequiredAcks == 1 {
		requiredAcks = kafka.RequireOne
	} else if cfg.RequiredAcks == 0 {
		requiredAcks = kafka.RequireNone
	}

	processingWriter := &kafka.Writer{
		Addr:         kafka.TCP(cfg.Brokers...),
		Topic:        cfg.ProcessingTopic,
		Balancer:     &kafka.LeastBytes{},
		WriteTimeout: writeTimeout,
		RequiredAcks: requiredAcks,
		BatchSize:    batchSize,
		BatchTimeout: batchTimeout,
		Async:        false,
	}

	statusWriter := &kafka.Writer{
		Addr:         kafka.TCP(cfg.Brokers...),
		Topic:        cfg.StatusTopic,
		Balancer:     &kafka.LeastBytes{},
		WriteTimeout: writeTimeout,
		RequiredAcks: requiredAcks,
		BatchSize:    batchSize,
		BatchTimeout: batchTimeout,
		Async:        false,
	}

	return &Publisher{
		processingWriter: processingWriter,
		statusWriter:     statusWriter,
		processingTopic:  cfg.ProcessingTopic,
		statusTopic:      cfg.StatusTopic,
	}, nil
}

// ensureTopics checks if topics exist and creates them if not
// ensureTopics checks if topics exist and creates only the missing ones
// ensureTopics checks if topics exist and creates only the missing ones
func ensureTopics(brokers []string, topics []string) error {
	if len(brokers) == 0 {
		return fmt.Errorf("no brokers provided")
	}

	// Dial the first broker to check existing topics
	conn, err := kafka.Dial("tcp", brokers[0])
	if err != nil {
		return fmt.Errorf("failed to dial broker: %w", err)
	}
	defer conn.Close()

	// Get list of existing partitions (and thus topics)
	partitions, err := conn.ReadPartitions()
	if err != nil {
		return fmt.Errorf("failed to read partitions: %w", err)
	}

	existingTopics := make(map[string]bool)
	for _, p := range partitions {
		existingTopics[p.Topic] = true
	}

	// Identify missing topics
	var missingTopics []string
	seen := make(map[string]bool)
	for _, topic := range topics {
		if topic == "" {
			continue
		}
		if !existingTopics[topic] && !seen[topic] {
			missingTopics = append(missingTopics, topic)
			seen[topic] = true
		}
	}

	if len(missingTopics) == 0 {
		return nil
	}

	// Use kafka.Client to create topics (handles controller discovery automatically)
	client := &kafka.Client{
		Addr:    kafka.TCP(brokers...),
		Timeout: 10 * time.Second,
	}

	var topicConfigs []kafka.TopicConfig
	for _, topic := range missingTopics {
		topicConfigs = append(topicConfigs, kafka.TopicConfig{
			Topic:             topic,
			NumPartitions:     3,
			ReplicationFactor: 1,
		})
	}

	resp, err := client.CreateTopics(context.Background(), &kafka.CreateTopicsRequest{
		Topics: topicConfigs,
	})
	if err != nil {
		return fmt.Errorf("failed to create topics: %w", err)
	}

	// Check for individual topic errors
	for _, err := range resp.Errors {
		if err != nil {
			// If topic already exists, ignore it (race condition)
			if kErr, ok := err.(kafka.Error); ok && kErr == kafka.TopicAlreadyExists {
				continue
			}
			return fmt.Errorf("failed to create topic: %w", err)
		}
	}

	return nil
}

// Close closes the Kafka writers
func (p *Publisher) Close() error {
	var err error
	if e := p.processingWriter.Close(); e != nil {
		err = e
	}
	if e := p.statusWriter.Close(); e != nil {
		err = e
	}
	return err
}

// VideoUploadCompletedEvent is published when a video upload is confirmed
type VideoUploadCompletedEvent struct {
	EventType          string            `json:"event_type"`
	VideoID            uuid.UUID         `json:"video_id"`
	UserID             uuid.UUID         `json:"user_id"`
	SourceFile         FileReference     `json:"source_file"`
	ThumbnailFile      *FileReference    `json:"thumbnail_file,omitempty"`
	RequestedQualities []string          `json:"requested_qualities"`
	ExtractAudio       bool              `json:"extract_audio"`
	Metadata           map[string]string `json:"metadata,omitempty"`
	Timestamp          int64             `json:"timestamp"`
}

// FileReference contains S3 file location info
type FileReference struct {
	Bucket string `json:"bucket"`
	Key    string `json:"key"`
}

// VideoProcessingStatusEvent is published when processing status changes
type VideoProcessingStatusEvent struct {
	EventType    string    `json:"event_type"`
	VideoID      uuid.UUID `json:"video_id"`
	Status       string    `json:"status"`
	Progress     int32     `json:"progress"`
	ErrorMessage string    `json:"error_message,omitempty"`
	Timestamp    int64     `json:"timestamp"`
}

// VideoDeletedEvent is published when a video is deleted
type VideoDeletedEvent struct {
	EventType string          `json:"event_type"`
	VideoID   uuid.UUID       `json:"video_id"`
	UserID    uuid.UUID       `json:"user_id"`
	Files     []FileReference `json:"files"`
	Timestamp int64           `json:"timestamp"`
}

// PublishVideoUploadCompleted publishes an upload completed event
func (p *Publisher) PublishVideoUploadCompleted(ctx context.Context, event VideoUploadCompletedEvent) error {
	event.EventType = "video.upload.completed"
	event.Timestamp = time.Now().Unix()

	return p.publishToProcessing(ctx, event.VideoID.String(), event)
}

// PublishVideoProcessingStatus publishes a processing status update
func (p *Publisher) PublishVideoProcessingStatus(ctx context.Context, event VideoProcessingStatusEvent) error {
	event.EventType = "video.processing.status"
	event.Timestamp = time.Now().Unix()

	return p.publishToStatus(ctx, event.VideoID.String(), event)
}

// PublishVideoDeleted publishes a video deleted event
func (p *Publisher) PublishVideoDeleted(ctx context.Context, event VideoDeletedEvent) error {
	event.EventType = "video.deleted"
	event.Timestamp = time.Now().Unix()

	return p.publishToProcessing(ctx, event.VideoID.String(), event)
}

// publishToProcessing publishes a message to the processing topic
func (p *Publisher) publishToProcessing(ctx context.Context, key string, event interface{}) error {
	value, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("failed to marshal event: %w", err)
	}

	msg := kafka.Message{
		Key:   []byte(key),
		Value: value,
	}

	if err := p.processingWriter.WriteMessages(ctx, msg); err != nil {
		return fmt.Errorf("failed to publish to processing topic: %w", err)
	}

	return nil
}

// publishToStatus publishes a message to the status topic
func (p *Publisher) publishToStatus(ctx context.Context, key string, event interface{}) error {
	value, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("failed to marshal event: %w", err)
	}

	msg := kafka.Message{
		Key:   []byte(key),
		Value: value,
	}

	if err := p.statusWriter.WriteMessages(ctx, msg); err != nil {
		return fmt.Errorf("failed to publish to status topic: %w", err)
	}

	return nil
}

// ThumbnailUploadedEvent is published when a custom thumbnail is uploaded
type ThumbnailUploadedEvent struct {
	EventType     string        `json:"event_type"`
	VideoID       uuid.UUID     `json:"video_id"`
	ThumbnailFile FileReference `json:"thumbnail_file"`
	Timestamp     int64         `json:"timestamp"`
}

// PublishThumbnailUploaded publishes a thumbnail uploaded event
func (p *Publisher) PublishThumbnailUploaded(ctx context.Context, event ThumbnailUploadedEvent) error {
	event.EventType = "video.thumbnail.uploaded"
	event.Timestamp = time.Now().Unix()

	return p.publishToProcessing(ctx, event.VideoID.String(), event)
}
