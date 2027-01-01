package llm

import (
	"context"
	"errors"

	"github.com/AtidC/AffiliateVideo/backend/internal/domain"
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

// VideoRefSpec describes one @VideoN reference clip's metadata.
// Note: URL is carried for persistence/transport only — prompt_templates.go and
// openai_compat.go MUST NEVER send video or audio URLs to text/image-only LLMs
// such as DeepSeek.
type VideoRefSpec struct {
	URL        string
	StartSec   float64
	EndSec     float64
	Purpose    string
	Note       string
	TimingHint string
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
	// SceneImageURL and SceneDescription hold an optional per-project scene reference.
	SceneImageURL    string
	SceneDescription string
	// VoiceAudioURL is an optional voice reference audio URL mapped to @Audio1.
	VoiceAudioURL string
	// SecondaryVoiceAudioURL is an optional 2nd speaker / off-screen viewer voice
	// reference (mapped to @Audio2 when VoiceAudioURL is also set, else @Audio1).
	SecondaryVoiceAudioURL string
	// VoiceMode is "character" (default, on-screen presenter), "narrator"
	// (off-screen studio VO; legacy alias "offscreen"), "offscreen_person"
	// (candid speaker behind the camera), or "none" (no speech / SFX & BGM only).
	VoiceMode string
	// Cast and ClipAudio hold optional v2.3 per-character visual/voice bindings
	// and independent narrator/BGM audio tracks.
	Cast              []domain.CastMemberSpec
	ClipAudio         *domain.ClipAudioSpec
	ProductImageEdits []string
	// PresetID selects the active affiliate preset ("product-demo",
	// "before-after", "pov-review", "tryon-fit", "problem-compare",
	// "unboxing-asmr", "allure-dance") or legacy preset IDs.
	PresetID string
	// Archetype selects the structural playbook ("presenter", "visual_proof",
	// "visual_asmr", "visual_rhythm", "dialogue_skit", "narrated_story").
	// Derived from PresetID when empty.
	Archetype string
	// VideoRefs describes attached @Video1..M clips (timeline, purpose, note,
	// timing hint). Raw URLs are never sent to DeepSeek / OpenAI-compat LLMs.
	VideoRefs []VideoRefSpec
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
	ProductImages   []string
}

// QAChecker is optionally implemented by LLM adapters that can run the
// Layer 2 Critic QA (physics, continuity, object conservation).
type QAChecker interface {
	CheckPromptQA(ctx context.Context, req QACheckRequest) (string, error)
}

// CompileRequest is the input for Stage 2: compiling an approved Thai
// storyboard into a photorealistic English HappyWan videoPrompt.
type CompileRequest struct {
	ProductTitle           string
	StoryboardJSON         string
	ProductImages          []string
	CharacterImageURL      string
	VoiceAudioURL          string
	SecondaryVoiceAudioURL string
	VoiceMode              string
	Cast                   []domain.CastMemberSpec
	ClipAudio              *domain.ClipAudioSpec
	ProductImageEdits      []string
	PresetID               string
	Archetype              string
	VideoRefs              []VideoRefSpec
	DurationSeconds        int
	SceneImageURL          string
	SceneDescription       string
	StoryboardGridURL      string
	StoryboardGridPanels   int
}

// PromptCompiler is optionally implemented by LLM adapters that run Stage 2
// HappyWan English compilation.
type PromptCompiler interface {
	CompileHappyWanPrompt(ctx context.Context, req CompileRequest) (string, error)
}
