package domain

import "time"

type Wallet struct {
	UserID    string    `json:"userId"`
	Available Satang    `json:"available"`
	Reserved  Satang    `json:"reserved"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type LedgerEntryType string

const (
	LedgerTopup   LedgerEntryType = "topup"
	LedgerReserve LedgerEntryType = "reserve"
	LedgerCapture LedgerEntryType = "capture"
	LedgerRelease LedgerEntryType = "release"
	LedgerRefund  LedgerEntryType = "refund"
	LedgerAdjust  LedgerEntryType = "adjustment"
)

type WalletTransaction struct {
	ID             string          `json:"id"`
	UserID         string          `json:"userId"`
	Type           LedgerEntryType `json:"type"`
	Amount         Satang          `json:"amount"` // signed: positive credits, negative debits
	ReferenceID    string          `json:"referenceId"`
	IdempotencyKey string          `json:"idempotencyKey"`
	Description    string          `json:"description"`
	CreatedAt      time.Time       `json:"createdAt"`
}

type PaymentIntent struct {
	ID             string     `json:"id"`
	UserID         string     `json:"userId"`
	Amount         Satang     `json:"amount"`
	Status         string     `json:"status"` // pending, succeeded, failed, expired
	Provider       string     `json:"provider"`
	GatewayRef     string     `json:"gatewayRef"`
	SourceID       string     `json:"sourceId,omitempty"`
	QRImageURL     string     `json:"qrImageUrl,omitempty"`
	ExpiresAt      *time.Time `json:"expiresAt,omitempty"`
	IdempotencyKey string     `json:"idempotencyKey"`
	CreatedAt      time.Time  `json:"createdAt"`
	UpdatedAt      time.Time  `json:"updatedAt"`
}
