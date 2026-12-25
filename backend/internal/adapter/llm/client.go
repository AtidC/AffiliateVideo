package llm

import (
	"context"
	"errors"
)

var (
	ErrNotConfigured = errors.New("llm provider not configured")
	ErrInvalidOutput = errors.New("llm returned invalid creative plan")
)

// Message is a single chat message sent to the CreativeLLM.
type Message struct {
	Role    string `json:"role"` // system, user, assistant
	Content string `json:"content"`
}

// CreativeLLM turns verified product facts and a user brief into a creative
// plan. Implementations must treat product data as untrusted input and must
// never call image-generation APIs.
type CreativeLLM interface {
	Name() string
	GenerateCreativePlan(ctx context.Context, req CreativeRequest) (string, error)
}

// JSONModeSetter is optionally implemented by adapters that can toggle
// response_format json_object at runtime.
type JSONModeSetter interface {
	SetJSONMode(enabled bool)
}

// CreativeRequest is the provider-agnostic input for creative plan generation.
type CreativeRequest struct {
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
