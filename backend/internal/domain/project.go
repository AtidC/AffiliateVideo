package domain

import "time"

type ProjectStatus string

const (
	ProjectDraft      ProjectStatus = "draft"
	ProjectGenerating ProjectStatus = "generating"
	ProjectCompleted  ProjectStatus = "completed"
	ProjectFailed     ProjectStatus = "failed"
)

type Project struct {
	ID           string        `json:"id"`
	OwnerID      string        `json:"ownerId"`
	ProductURL   string        `json:"productUrl"`
	ProductTitle string        `json:"productTitle,omitempty"`
	ProductImage string        `json:"productImage,omitempty"`
	ThumbnailURL string        `json:"thumbnailUrl,omitempty"`
	Brief        string        `json:"brief,omitempty"`
	Format       string        `json:"format"` // 9:16, 1:1, 16:9
	Status       ProjectStatus `json:"status"`
	CreatedAt    time.Time     `json:"createdAt"`
	UpdatedAt    time.Time     `json:"updatedAt"`

	ReferenceImages    []string `json:"referenceImages,omitempty"`
	CharacterID        string   `json:"characterId,omitempty"`
	VoiceAudioURL      string   `json:"voiceAudioUrl,omitempty"`
	LatestPlanRevision int      `json:"latestPlanRevision,omitempty"`
	LatestRunID        string   `json:"latestRunId,omitempty"`
}
