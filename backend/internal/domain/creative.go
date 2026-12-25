package domain

import "time"

const CreativePlanSchemaVersion = "1.4"

type CreativePlan struct {
	SchemaVersion string            `json:"schemaVersion"`
	ProjectID     string            `json:"projectId"`
	Revision      int               `json:"revision"`
	ProductTitle  string            `json:"productTitle"`
	Product       ProductFacts      `json:"product"`
	Audience      string            `json:"audience"`
	Concept       string            `json:"concept"`
	Character     string            `json:"character"`
	Visual        string            `json:"visualDirection"`
	Hook          string            `json:"hook"`
	Script        string            `json:"script"`
	Audio         string            `json:"audio"`
	CTA           string            `json:"cta"`
	Rationale     string            `json:"rationale"`
	VideoPrompt   string            `json:"videoPrompt"`
	Scenes        []StoryboardScene `json:"scenes"`
	Status        string            `json:"status"` // draft, approved
	CreatedAt     time.Time         `json:"createdAt"`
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

type CreativeComponent struct {
	ID        string    `json:"id"`
	ProjectID string    `json:"projectId"`
	Kind      string    `json:"kind"` // concept, audience, character, visual, hook, script, audio, cta, scene-01...
	Version   int       `json:"version"`
	Content   string    `json:"content"`
	UpdatedAt time.Time `json:"updatedAt"`
}
