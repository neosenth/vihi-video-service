package models

import (
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Hashtag represents a hashtag that can be used in video descriptions
type Hashtag struct {
	ID        uuid.UUID `db:"id"`
	Name      string    `db:"name"`
	UseCount  int64     `db:"use_count"`
	CreatedAt time.Time `db:"created_at"`
	UpdatedAt time.Time `db:"updated_at"`
}

// VideoHashtag represents the association between a video and a hashtag
type VideoHashtag struct {
	VideoID   uuid.UUID `db:"video_id"`
	HashtagID uuid.UUID `db:"hashtag_id"`
	CreatedAt time.Time `db:"created_at"`
}

// VideoMention represents a user mentioned in a video description
type VideoMention struct {
	VideoID         uuid.UUID `db:"video_id"`
	MentionedUserID uuid.UUID `db:"mentioned_user_id"`
	CreatedAt       time.Time `db:"created_at"`
}

// hashtagRegex matches hashtags in text (e.g., #example)
var hashtagRegex = regexp.MustCompile(`#(\w+)`)

// mentionRegex matches mentions in text (e.g., @username)
var mentionRegex = regexp.MustCompile(`@(\w+)`)

// ExtractHashtags extracts all hashtags from a text string
func ExtractHashtags(text string) []string {
	matches := hashtagRegex.FindAllStringSubmatch(text, -1)
	hashtags := make([]string, 0, len(matches))
	seen := make(map[string]bool)

	for _, match := range matches {
		if len(match) > 1 {
			tag := strings.ToLower(match[1])
			if !seen[tag] && len(tag) > 0 && len(tag) <= 100 {
				seen[tag] = true
				hashtags = append(hashtags, tag)
			}
		}
	}

	return hashtags
}

// ExtractMentions extracts all @mentions from a text string
func ExtractMentions(text string) []string {
	matches := mentionRegex.FindAllStringSubmatch(text, -1)
	mentions := make([]string, 0, len(matches))
	seen := make(map[string]bool)

	for _, match := range matches {
		if len(match) > 1 {
			username := strings.ToLower(match[1])
			if !seen[username] && len(username) > 0 {
				seen[username] = true
				mentions = append(mentions, username)
			}
		}
	}

	return mentions
}

// NormalizeHashtag normalizes a hashtag name (lowercase, no # prefix)
func NormalizeHashtag(tag string) string {
	tag = strings.TrimPrefix(tag, "#")
	tag = strings.ToLower(tag)
	tag = strings.TrimSpace(tag)
	return tag
}

// IsValidHashtag checks if a hashtag is valid
func IsValidHashtag(tag string) bool {
	tag = NormalizeHashtag(tag)
	if len(tag) == 0 || len(tag) > 100 {
		return false
	}
	// Must be alphanumeric (and underscore)
	matched, _ := regexp.MatchString(`^[a-z0-9_]+$`, tag)
	return matched
}

