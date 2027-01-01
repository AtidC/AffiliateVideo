package domain

import (
	"strings"
	"time"
	"unicode/utf8"
)

const PromptPlanSchemaVersion = "2.0"

// LegacyPromptPlanSchemaVersion keeps plans stored in D1 by earlier
// revisions loadable and validatable.
const LegacyPromptPlanSchemaVersion = "1.4"

const (
	PromptStageStoryboard = "storyboard"
	PromptStageCompiled   = "compiled"
)

const (
	VoiceModeCharacter       = "character"
	VoiceModeNarrator        = "narrator"
	VoiceModeOffscreenPerson = "offscreen_person"
	VoiceModeNone            = "none"
	VoiceModeLegacyOffscreen = "offscreen"
)

const (
	ArchetypePresenter     = "presenter"
	ArchetypeVisualProof   = "visual_proof"
	ArchetypeVisualASMR    = "visual_asmr"
	ArchetypeVisualRhythm  = "visual_rhythm"
	ArchetypeDialogueSkit  = "dialogue_skit"
	ArchetypeNarratedStory = "narrated_story"
)

// v2.4 Cast & Voice Model constants (aligned with HappyWan prompt guide §1.8).
const (
	VisualSourceAI        = "ai"
	VisualSourceSaved     = "saved"
	VisualSourceUpload    = "upload"
	VisualSourceOffscreen = "offscreen"

	// Deprecated v2.3 speaking-role constants retained for backward compatibility
	// with legacy D1 payloads; no longer enforced or locked in prompts.
	SpeakingRoleSynced         = "synced"
	SpeakingRoleInnerMonologue = "inner_monologue"
	SpeakingRoleOffscreen      = "offscreen"
	SpeakingRoleSilent         = "silent"

	VoiceSourceAI             = "ai"
	VoiceSourceVoiceReference = "voice_reference"
	VoiceSourceVocalTrack     = "vocal_track"

	BGMModeAI           = "ai"
	BGMModeNone         = "none"
	BGMModeBGMReference = "bgm_reference"

	MaxCastMembers = 5

	ReferenceTraitFace = "face"
	ReferenceTraitHair = "hair"
	ReferenceTraitBody = "body"
	MaxVisualTraitsLen = 300

	ProductImageEditNone     = "none"
	ProductImageEditCropHead = "crop_head"
	ProductImageEditBlurFace = "blur_face"
)

// CastMemberSpec binds one character's visual identity and voice source
// together. Per-shot speaking mode (synced / inner monologue / off-screen /
// silent) is decided dynamically by LLM_CREATIVE unless clipAudio.noSpeech is set.
type CastMemberSpec struct {
	ID           string `json:"id,omitempty"`
	Name         string `json:"name"`
	VisualSource string `json:"visualSource"` // ai | saved | upload | offscreen
	CharacterID  string `json:"characterId,omitempty"`
	ImageURL     string `json:"imageUrl,omitempty"`
	// SpeakingRole is deprecated (v2.3) and kept optional only for backward
	// compatibility with older D1 payloads; it is ignored for prompt locking.
	SpeakingRole string `json:"speakingRole,omitempty"`
	VoiceSource     string   `json:"voiceSource"` // ai | voice_reference | vocal_track
	VoiceTraits     string   `json:"voiceTraits,omitempty"`
	VisualTraits    string   `json:"visualTraits,omitempty"`
	ReferenceTraits []string `json:"referenceTraits,omitempty"`
	AudioURL        string   `json:"audioUrl,omitempty"`
}

// NarratorAudioSpec configures the clip-level off-screen studio VO narrator.
type NarratorAudioSpec struct {
	Enabled     bool   `json:"enabled"`
	Source      string `json:"source"` // ai | voice_reference | vocal_track
	VoiceTraits string `json:"voiceTraits,omitempty"`
	AudioURL    string `json:"audioUrl,omitempty"`
}

// BGMAudioSpec configures the clip-level background music policy or track.
type BGMAudioSpec struct {
	Mode     string `json:"mode"` // ai | none | bgm_reference
	Prompt   string `json:"prompt,omitempty"`
	AudioURL string `json:"audioUrl,omitempty"`
}

// ClipAudioSpec holds clip-level audio constraints independent from cast[].
type ClipAudioSpec struct {
	NoSpeech bool              `json:"noSpeech,omitempty"`
	Narrator NarratorAudioSpec `json:"narrator"`
	BGM      BGMAudioSpec      `json:"bgm"`
}

// HasCastOrClipAudio reports whether the v2.4 cast/clipAudio model is active.
func HasCastOrClipAudio(cast []CastMemberSpec, ca *ClipAudioSpec) bool {
	return len(cast) > 0 || ca != nil
}

// IsNoSpeech reports whether clipAudio explicitly forbids all human speech
// across the entire clip (while still permitting BGM).
func IsNoSpeech(ca *ClipAudioSpec) bool {
	return ca != nil && ca.NoSpeech
}

// ValidateCastAndClipAudio validates optional v2.4 cast[] and clipAudio specs.
func ValidateCastAndClipAudio(cast []CastMemberSpec, ca *ClipAudioSpec) error {
	if len(cast) > MaxCastMembers {
		return &castValidationError{msg: "at most 5 cast members are allowed"}
	}
	for _, c := range cast {
		vs := strings.ToLower(strings.TrimSpace(c.VisualSource))
		switch vs {
		case VisualSourceAI, VisualSourceSaved, VisualSourceUpload, VisualSourceOffscreen:
		default:
			return &castValidationError{msg: "invalid cast visualSource"}
		}
		voiceSrc := strings.ToLower(strings.TrimSpace(c.VoiceSource))
		if voiceSrc != "" {
			switch voiceSrc {
			case VoiceSourceAI, VoiceSourceVoiceReference, VoiceSourceVocalTrack:
			default:
				return &castValidationError{msg: "invalid cast voiceSource"}
			}
		}
		if img := strings.TrimSpace(c.ImageURL); img != "" && !strings.HasPrefix(img, "https://") {
			return &castValidationError{msg: "cast imageUrl must be https"}
		}
		if aud := strings.TrimSpace(c.AudioURL); aud != "" && !strings.HasPrefix(aud, "https://") {
			return &castValidationError{msg: "cast audioUrl must be https"}
		}
		if utf8.RuneCountInString(strings.TrimSpace(c.VisualTraits)) > MaxVisualTraitsLen {
			return &castValidationError{msg: "cast visualTraits must not exceed 300 characters"}
		}
		for _, rawTrait := range c.ReferenceTraits {
			trait := strings.ToLower(strings.TrimSpace(rawTrait))
			switch trait {
			case ReferenceTraitFace, ReferenceTraitHair, ReferenceTraitBody:
			default:
				return &castValidationError{msg: "invalid cast referenceTraits"}
			}
		}
	}
	if ca != nil {
		ns := strings.ToLower(strings.TrimSpace(ca.Narrator.Source))
		if ca.Narrator.Enabled || ns != "" {
			switch ns {
			case VoiceSourceAI, VoiceSourceVoiceReference, VoiceSourceVocalTrack:
			default:
				return &castValidationError{msg: "invalid clipAudio narrator source"}
			}
		}
		if aud := strings.TrimSpace(ca.Narrator.AudioURL); aud != "" && !strings.HasPrefix(aud, "https://") {
			return &castValidationError{msg: "clipAudio narrator audioUrl must be https"}
		}
		bm := strings.ToLower(strings.TrimSpace(ca.BGM.Mode))
		if bm != "" {
			switch bm {
			case BGMModeAI, BGMModeNone, BGMModeBGMReference:
			default:
				return &castValidationError{msg: "invalid clipAudio bgm mode"}
			}
		}
		if aud := strings.TrimSpace(ca.BGM.AudioURL); aud != "" && !strings.HasPrefix(aud, "https://") {
			return &castValidationError{msg: "clipAudio bgm audioUrl must be https"}
		}
	}
	return nil
}

type castValidationError struct {
	msg string
}

func (e *castValidationError) Error() string { return e.msg }

// DeriveVoiceModeFromCast computes the effective legacy voiceMode summary from
// v2.4 cast[] + clipAudio specs (returns "" when neither is set).
// Speaking mode is NOT forced per character; only visualSource=="offscreen"
// and clipAudio.noSpeech constrain visibility or speech.
func DeriveVoiceModeFromCast(cast []CastMemberSpec, ca *ClipAudioSpec) string {
	if !HasCastOrClipAudio(cast, ca) {
		return ""
	}
	if IsNoSpeech(ca) {
		return VoiceModeNone
	}
	hasOnScreen := false
	hasOffscreen := false
	for _, c := range cast {
		vs := strings.ToLower(strings.TrimSpace(c.VisualSource))
		if vs == VisualSourceOffscreen {
			hasOffscreen = true
		} else {
			hasOnScreen = true
		}
	}
	switch {
	case hasOnScreen:
		return VoiceModeCharacter
	case hasOffscreen:
		return VoiceModeOffscreenPerson
	case ca != nil && ca.Narrator.Enabled:
		return VoiceModeNarrator
	default:
		return VoiceModeOffscreenPerson
	}
}

// CastAllSilentAndNoNarrator is kept as a deprecated alias for IsNoSpeech.
func CastAllSilentAndNoNarrator(_ []CastMemberSpec, ca *ClipAudioSpec) bool {
	return IsNoSpeech(ca)
}

// CountCastImageRefs returns the number of on-screen cast members with an imageUrl.
func CountCastImageRefs(cast []CastMemberSpec) int {
	count := 0
	for _, c := range cast {
		if strings.ToLower(strings.TrimSpace(c.VisualSource)) == VisualSourceOffscreen {
			continue
		}
		if strings.TrimSpace(c.ImageURL) != "" {
			count++
		}
	}
	return count
}

// BGMDisallowsMusic reports whether clipAudio explicitly sets bgm.mode="none".
func BGMDisallowsMusic(ca *ClipAudioSpec) bool {
	return ca != nil && strings.EqualFold(strings.TrimSpace(ca.BGM.Mode), BGMModeNone)
}

// BGMUsesReference reports whether clipAudio explicitly binds a BGM audio file.
func BGMUsesReference(ca *ClipAudioSpec) bool {
	return ca != nil && strings.EqualFold(strings.TrimSpace(ca.BGM.Mode), BGMModeBGMReference) && strings.TrimSpace(ca.BGM.AudioURL) != ""
}

// IsValidVoiceMode reports whether mode is empty or a supported voice mode
// (including the legacy "offscreen" alias).
func IsValidVoiceMode(mode string) bool {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "", VoiceModeCharacter, VoiceModeNarrator, VoiceModeOffscreenPerson, VoiceModeNone, VoiceModeLegacyOffscreen:
		return true
	default:
		return false
	}
}

// NormalizeVoiceMode canonicalizes user/client voice mode values, mapping the
// legacy "offscreen" alias to "narrator".
func NormalizeVoiceMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case VoiceModeNarrator, VoiceModeLegacyOffscreen:
		return VoiceModeNarrator
	case VoiceModeOffscreenPerson:
		return VoiceModeOffscreenPerson
	case VoiceModeNone:
		return VoiceModeNone
	default:
		return VoiceModeCharacter
	}
}

// ResolveArchetype returns a canonical archetype from an explicit archetype
// value or by mapping current v2.2 and legacy preset IDs.
func ResolveArchetype(presetID, archetype string) string {
	switch strings.ToLower(strings.TrimSpace(archetype)) {
	case ArchetypePresenter:
		return ArchetypePresenter
	case ArchetypeVisualProof:
		return ArchetypeVisualProof
	case ArchetypeVisualASMR:
		return ArchetypeVisualASMR
	case ArchetypeVisualRhythm:
		return ArchetypeVisualRhythm
	case ArchetypeDialogueSkit:
		return ArchetypeDialogueSkit
	case ArchetypeNarratedStory:
		return ArchetypeNarratedStory
	}
	switch strings.ToLower(strings.TrimSpace(presetID)) {
	case "product-demo", "before-after", "tryon-fit":
		return ArchetypeVisualProof
	case "pov-review", "problem-compare", "edutainment-tips", "presenter-solve", "solve-in-3s", "life-hack-value":
		return ArchetypePresenter
	case "unboxing-asmr", "hands-asmr-proof", "hands-on-proof", "asmr-aesthetic", "food-craving-taste":
		return ArchetypeVisualASMR
	case "allure-dance":
		return ArchetypeVisualRhythm
	case "emotional-drama", "relatable-comedy", "skit-convert", "mini-drama-series", "comedy-punchline":
		return ArchetypeDialogueSkit
	case "lifestyle-grwm", "pov-story", "daily-pov":
		return ArchetypeNarratedStory
	default:
		return ArchetypePresenter
	}
}

// ResolveModelTier returns the 3-tier single-hop creative model routing tier
// (1 = base creative, 2 = Thai social/tips, 3 = emotion & humor).
func ResolveModelTier(presetID, archetype string) int {
	switch strings.ToLower(strings.TrimSpace(presetID)) {
	case "emotional-drama", "relatable-comedy", "mini-drama-series", "comedy-punchline", "skit-convert":
		return 3
	case "pov-review", "problem-compare", "lifestyle-grwm", "edutainment-tips", "pov-story", "daily-pov":
		return 2
	case "product-demo", "before-after", "tryon-fit", "unboxing-asmr", "allure-dance",
		"presenter-solve", "solve-in-3s", "life-hack-value",
		"hands-asmr-proof", "hands-on-proof", "asmr-aesthetic", "food-craving-taste":
		return 1
	}
	switch ResolveArchetype(presetID, archetype) {
	case ArchetypeDialogueSkit:
		return 3
	case ArchetypeNarratedStory:
		return 2
	default:
		return 1
	}
}

// CharacterVoiceSpec binds a character's visual identity and vocal traits in
// one HappyWan-friendly block.
type CharacterVoiceSpec struct {
	Name       string `json:"name"`
	Role       string `json:"role,omitempty"`
	OnScreen   bool   `json:"onScreen"`
	Appearance string `json:"appearance,omitempty"`
	Voice      string `json:"voice,omitempty"`
	ImageRef   string `json:"imageRef,omitempty"`
	AudioRef   string `json:"audioRef,omitempty"`
}

// v2.5 Chronological 2-type screenplay beats constants (Model B).
const (
	BeatTypeDirection = "direction"
	BeatTypeLine      = "line"
	// Legacy beat types accepted for backward compatibility with older D1 plans.
	BeatTypeAction = "action"
	BeatTypeSFX    = "sfx"

	BeatModeSynced         = "synced"
	BeatModeOffscreen      = "offscreen"
	BeatModeVO             = "vo"
	BeatModeInnerMonologue = "inner_monologue"
)

// ShotBeat represents one chronological screenplay event inside a shot (v2.5).
// Canonical types are "direction" (action + camera + {SFX} + music/silence cues)
// and "line" (structured speech). Legacy types "action" and "sfx" remain accepted
// for backward compatibility with older D1 plans.
type ShotBeat struct {
	Type     string `json:"type"`               // direction | line (legacy: action | sfx)
	Speaker  string `json:"speaker,omitempty"`  // for type=line
	Delivery string `json:"delivery,omitempty"` // emotion/pace cue for type=line
	Mode     string `json:"mode,omitempty"`     // synced | offscreen | vo | inner_monologue
	Text     string `json:"text"`
}

// VideoReference represents a user-attached reference video clip mapped to
// @VideoN (and Higgsfield video_urls) with a timeline segment and purpose.
type VideoReference struct {
	URL        string  `json:"url"`
	StartSec   float64 `json:"startSec"`
	EndSec     float64 `json:"endSec"`
	Purpose    string  `json:"purpose"` // demo_action, camera_motion, pacing_transition, lighting_style, other
	Note       string  `json:"note,omitempty"`
	TimingHint string  `json:"timingHint,omitempty"`
}

// ReferenceMapping is one @ImageN / @VideoN / @AudioN One-Job-Per-Reference entry.
type ReferenceMapping struct {
	Code   string `json:"code"`
	Role   string `json:"role,omitempty"`
	Retain string `json:"retain"`
	Ignore string `json:"ignore,omitempty"`
}

// PromptShot is one timed beat in the HappyWan-native slim plan.
// Beats is the canonical shot body (v2.5 chronological 2-type screenplay beats:
// "direction" + "line"). Action, Camera, Dialogue, and Audio are legacy/optional
// fields retained solely for backward compatibility with older D1 plans.
type PromptShot struct {
	Index    int        `json:"index"`
	StartSec float64    `json:"startSec"`
	EndSec   float64    `json:"endSec"`
	Tag      string     `json:"tag,omitempty"`
	Beats    []ShotBeat `json:"beats,omitempty"`
	Action   string     `json:"action,omitempty"`
	Camera   string     `json:"camera,omitempty"`
	Dialogue string     `json:"dialogue,omitempty"`
	Audio    string     `json:"audio,omitempty"`
}

const (
	StoryboardGridGenerating = "generating"
	StoryboardGridReady      = "ready"
	StoryboardGridFailed     = "failed"
)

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
	Overview               string               `json:"overview,omitempty"`
	VoiceDirection         string               `json:"voiceDirection,omitempty"`
	VoiceAudioURL          string               `json:"voiceAudioUrl,omitempty"`
	SecondaryVoiceAudioURL string               `json:"secondaryVoiceAudioUrl,omitempty"`
	VoiceMode              string               `json:"voiceMode,omitempty"` // character, narrator, offscreen_person, none (legacy: offscreen)
	VideoReferences        []VideoReference     `json:"videoReferences,omitempty"`
	ReferenceMappings      []ReferenceMapping   `json:"referenceMappings,omitempty"`
	ObjectInventory        []string             `json:"objectInventory,omitempty"`
	Shots                  []PromptShot         `json:"shots,omitempty"`
	TargetDurationSec      int                  `json:"targetDurationSeconds,omitempty"`
	ReferenceCount         int                  `json:"referenceCount,omitempty"`
	Stage                  string               `json:"stage,omitempty"` // storyboard, compiled (empty = legacy single-stage)
	// v2.1 screenplay & preset fields (all optional for backward compatibility).
	PresetID             string               `json:"presetId,omitempty"`
	Archetype            string               `json:"archetype,omitempty"`
	Characters           []CharacterVoiceSpec `json:"characters,omitempty"`
	PerformanceDirection string               `json:"performanceDirection,omitempty"`
	SoundPolicy          string               `json:"soundPolicy,omitempty"`
	CameraGrammar        string               `json:"cameraGrammar,omitempty"`
	Ending               string               `json:"ending,omitempty"`
	// v2.3 cast & clipAudio model (all optional for backward compatibility).
	Cast              []CastMemberSpec `json:"cast,omitempty"`
	ClipAudio         *ClipAudioSpec   `json:"clipAudio,omitempty"`
	ProductImageEdits []string         `json:"productImageEdits,omitempty"`
	// Optional per-project scene reference (no scene library).
	SceneImageURL    string `json:"sceneImageUrl,omitempty"`
	SceneDescription string `json:"sceneDescription,omitempty"`
	// Storyboard Shot Grid reference (generated once automatically after LLM_CREATIVE).
	StoryboardGridURL          string `json:"storyboardGridUrl,omitempty"`
	StoryboardGridStatus       string `json:"storyboardGridStatus,omitempty"`
	StoryboardGridJobID        string `json:"storyboardGridJobId,omitempty"`
	StoryboardGridModel        string `json:"storyboardGridModel,omitempty"`
	StoryboardGridError        string `json:"storyboardGridError,omitempty"`
	CompiledWithStoryboardGrid bool   `json:"compiledWithStoryboardGrid,omitempty"`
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
	Category   string `json:"category"` // object_count, continuity, physics, factuality, other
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
