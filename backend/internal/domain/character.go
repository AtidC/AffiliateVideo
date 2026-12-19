package domain

import "time"

type CharacterAsset struct {
	ID        string    `json:"id"`
	OwnerID   string    `json:"ownerId"`
	Name      string    `json:"name"`
	SourceURI string    `json:"sourceUri"`
	Status    string    `json:"status"` // active, deleted
	Version   int       `json:"version"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type FaceConsent struct {
	ID           string    `json:"id"`
	UserID       string    `json:"userId"`
	CharacterID  string    `json:"characterId"`
	ConsentText  string    `json:"consentTextVersion"`
	Acknowledged bool      `json:"acknowledged"`
	CreatedAt    time.Time `json:"createdAt"`
}
