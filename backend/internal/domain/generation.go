package domain

import "time"

type RunStatus string

const (
	RunQueued                 RunStatus = "queued"
	RunReserved               RunStatus = "reserved"
	RunSubmitted              RunStatus = "submitted"
	RunProcessing             RunStatus = "processing"
	RunSucceeded              RunStatus = "succeeded"
	RunFailed                 RunStatus = "failed"
	RunCancelled              RunStatus = "cancelled"
	RunReconciliationRequired RunStatus = "reconciliation_required"
)

type GenerationRun struct {
	ID             string    `json:"id"`
	ProjectID      string    `json:"projectId"`
	OwnerID        string    `json:"ownerId"`
	PlanRevision   int       `json:"planRevision"`
	Estimate       Satang    `json:"estimate"`
	Reserved       Satang    `json:"reserved"`
	Actual         Satang    `json:"actual"`
	Status         RunStatus `json:"status"`
	IdempotencyKey string    `json:"idempotencyKey"`
	CreatedAt      time.Time `json:"createdAt"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

type SceneStatus string

const (
	SceneQueued     SceneStatus = "queued"
	SceneSubmitted  SceneStatus = "submitted"
	SceneProcessing SceneStatus = "processing"
	SceneSucceeded  SceneStatus = "succeeded"
	SceneFailed     SceneStatus = "failed"
	SceneCancelled  SceneStatus = "cancelled"
)

type GenerationScene struct {
	ID            string      `json:"id"`
	RunID         string      `json:"runId"`
	SceneID       string      `json:"sceneId"`
	ProviderJobID string      `json:"providerJobId,omitempty"`
	Status        SceneStatus `json:"status"`
	OutputURI     string      `json:"outputUri,omitempty"`
	DurationSec   int         `json:"durationSeconds"`
	ActualCost    Satang      `json:"actualCost"`
	ErrorMessage  string      `json:"errorMessage,omitempty"`
	UpdatedAt     time.Time   `json:"updatedAt"`
}

type UsageReceipt struct {
	ID             string    `json:"id"`
	RunID          string    `json:"runId"`
	Estimate       Satang    `json:"estimate"`
	Actual         Satang    `json:"actual"`
	Released       Satang    `json:"released"`
	PricingVersion string    `json:"pricingVersion"`
	CreatedAt      time.Time `json:"createdAt"`
}
