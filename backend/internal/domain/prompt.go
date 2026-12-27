package domain

import "time"

const PromptPlanSchemaVersion = "2.0"

// LegacyPromptPlanSchemaVersion keeps plans stored in D1 by earlier
// revisions loadable and validatable.
const LegacyPromptPlanSchemaVersion = "1.4"

// ReferenceMapping is one @ImageN One-Job-Per-Reference entry.
type ReferenceMapping struct {
	Code   string `json:"code"`
	Role   string `json:"role,omitempty"`
	Retain string `json:"retain"`
	Ignore string `json:"ignore,omitempty"`
}

// PromptShot is one timed beat in the HappyWan-native slim plan.
type PromptShot struct {
	Index    int     `json:"index"`
	StartSec float64 `json:"startSec"`
	EndSec   float64 `json:"endSec"`
	Tag      string  `json:"tag,omitempty"`
	Action   string  `json:"action"`
	Camera   string  `json:"camera"`
	Dialogue string  `json:"dialogue,omitempty"`
	Audio    string  `json:"audio,omitempty"`
}

type VideoPromptPlan struct {
	SchemaVersion string            `json:"schemaVersion"`
	ProjectID     string            `json:"projectId"`
	Revision      int               `json:"revision"`
	ProductTitle  string            `json:"productTitle"`
	Product       ProductFacts      `json:"product"`
	Audience      string            `json:"audience,omitempty"`
	Concept       string            `json:"concept,omitempty"`
	Character     string            `json:"character"`
	Visual        string            `json:"visualDirection"`
	Hook          string            `json:"hook,omitempty"`
	Script        string            `json:"script,omitempty"`
	Audio         string            `json:"audio,omitempty"`
	CTA           string            `json:"cta,omitempty"`
	Rationale     string            `json:"rationale,omitempty"`
	VideoPrompt   string            `json:"videoPrompt"`
	Scenes        []StoryboardScene `json:"scenes,omitempty"`
	Status        string            `json:"status"` // draft, approved
	CreatedAt     time.Time         `json:"createdAt"`
	// v2.0 HappyWan-native fields (all optional for v1.4 compatibility).
	Overview          string             `json:"overview,omitempty"`
	ReferenceMappings []ReferenceMapping `json:"referenceMappings,omitempty"`
	ObjectInventory   []string           `json:"objectInventory,omitempty"`
	Shots             []PromptShot       `json:"shots,omitempty"`
	TargetDurationSec int                `json:"targetDurationSeconds,omitempty"`
	ReferenceCount    int                `json:"referenceCount,omitempty"`
}

type ProductFacts struct {
	Facts   []string `json:"facts"`
	Unknown []string `json:"unknowns"`
}

type StoryboardScene struct {
	SceneID         string `json:"sceneId"`
	DurationSeconds int    `json:"durationSeconds"`
	Purpose         string `json:"purpose"`
	VisualAction    string `json:"visualAction"`
	Camera          string `json:"camera"`
	Voiceover       string `json:"voiceover"`
	OnScreenText    string `json:"onScreenText"`
	R2VPrompt       string `json:"r2vPrompt"`
}

type PromptComponent struct {
	ID        string    `json:"id"`
	ProjectID string    `json:"projectId"`
	Kind      string    `json:"kind"` // concept, audience, character, visual, hook, script, audio, cta, scene-01...
	Version   int       `json:"version"`
	Content   string    `json:"content"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// PromptQAIssue is one finding from the Layer 2 Critic LLM QA.
type PromptQAIssue struct {
	Severity   string `json:"severity"` // pass, warning, error
	Category   string `json:"category"` // object_count, continuity, physics, other
	Shot       string `json:"shot,omitempty"`
	Message    string `json:"message"`
	Suggestion string `json:"suggestion,omitempty"`
}

// PromptQAReport is the Layer 2 Critic LLM QA result for one plan revision.
type PromptQAReport struct {
	ProjectID string          `json:"projectId"`
	Revision  int             `json:"revision"`
	Status    string          `json:"status"` // pass, warning, error
	Summary   string          `json:"summary"`
	Issues    []PromptQAIssue `json:"issues"`
	CheckedAt time.Time       `json:"checkedAt"`
	Cached    bool            `json:"cached"`
}
