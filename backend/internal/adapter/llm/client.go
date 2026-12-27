package llm

import (
	"context"
	"errors"
)

var (
	ErrNotConfigured = errors.New("llm provider not configured")
	ErrInvalidOutput = errors.New("llm returned invalid video prompt plan")
)

// Message is a single chat message sent to the PromptLLM.
type Message struct {
	Role    string `json:"role"` // system, user, assistant
	Content string `json:"content"`
}

// PromptLLM turns verified product facts and a user brief into a creative
// plan. Implementations must treat product data as untrusted input and must
// never call image-generation APIs.
type PromptLLM interface {
	Name() string
	GenerateVideoPromptPlan(ctx context.Context, req PromptRequest) (string, error)
}

// JSONModeSetter is optionally implemented by adapters that can toggle
// response_format json_object at runtime.
type JSONModeSetter interface {
	SetJSONMode(enabled bool)
}

// PromptRequest is the provider-agnostic input for creative plan generation.
type PromptRequest struct {
	ProductTitle string
	ProductFacts []string
	Unknowns     []string
	Brief        string
	Format       string
	Character    string
	Feedback     string
	CurrentPlan  string
	// ProductImages are publicly accessible image URLs the user selected for
	// visual analysis. Adapters may ignore them (text-only) or send them as
	// multimodal image_url parts.
	ProductImages []string
	// DurationSeconds is the user-selected target video length (0 = default
	// 15s, clamped 2..45).
	DurationSeconds int
	// CharacterImageURL is an optional character sheet reference appended as
	// the last labeled vision image.
	CharacterImageURL string
	// IsRefine marks a revision request so adapters can use cheaper
	// reasoning settings.
	IsRefine bool
}

// QACheckRequest is the input for the Layer 2 Critic LLM prompt QA.
type QACheckRequest struct {
	ProductTitle    string
	VideoPrompt     string
	DurationSeconds int
	ReferenceCount  int
}

// QAChecker is optionally implemented by LLM adapters that can run the
// Layer 2 Critic QA (physics, continuity, object conservation).
type QAChecker interface {
	CheckPromptQA(ctx context.Context, req QACheckRequest) (string, error)
}
