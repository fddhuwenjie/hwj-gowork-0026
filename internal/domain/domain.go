package domain

import (
	"errors"
	"time"
)

var (
	ErrNotFound           = errors.New("not found")
	ErrConflict           = errors.New("conflict")
	ErrInvalidInput       = errors.New("invalid input")
	ErrPreconditionFailed = errors.New("precondition failed")
)

type BatchStatus string

const (
	BatchStatusQuarantine        BatchStatus = "quarantine"
	BatchStatusStored            BatchStatus = "stored"
	BatchStatusRotationScheduled BatchStatus = "rotation_scheduled"
)

type RotationStatus string

const (
	RotationStatusPending   RotationStatus = "pending"
	RotationStatusCompleted RotationStatus = "completed"
	RotationStatusCancelled RotationStatus = "cancelled"
)

type Batch struct {
	ID               string      `json:"id"`
	Species          string      `json:"species"`
	RequiredZone     string      `json:"required_zone"`
	Quantity         int         `json:"quantity"`
	RetainedQuantity int         `json:"retained_quantity"`
	Status           BatchStatus `json:"status"`
	StorageID        string      `json:"storage_id,omitempty"`
	CreatedAt        time.Time   `json:"created_at"`
	UpdatedAt        time.Time   `json:"updated_at"`
}

type Freezer struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Zone string `json:"zone"`
}

type StoragePosition struct {
	ID        string `json:"id"`
	FreezerID string `json:"freezer_id"`
	Label     string `json:"label"`
	Capacity  int    `json:"capacity"`
	Used      int    `json:"used"`
}

type ViabilityTest struct {
	ID            string    `json:"id"`
	BatchID       string    `json:"batch_id"`
	TestedAt      time.Time `json:"tested_at"`
	SampleCount   int       `json:"sample_count"`
	ConsumedCount int       `json:"consumed_count"`
	RetainedCount int       `json:"retained_count"`
	Viability     float64   `json:"viability"`
	Notes         string    `json:"notes,omitempty"`
}

type RotationPlan struct {
	ID              string         `json:"id"`
	BatchID         string         `json:"batch_id"`
	TargetStorageID string         `json:"target_storage_id"`
	PlannedAt       time.Time      `json:"planned_at"`
	CompletedAt     *time.Time     `json:"completed_at,omitempty"`
	Status          RotationStatus `json:"status"`
	Reason          string         `json:"reason,omitempty"`
}

type RiskItem struct {
	BatchID         string    `json:"batch_id"`
	Species         string    `json:"species"`
	CurrentZone     string    `json:"current_zone"`
	LastViability   float64   `json:"last_viability"`
	Trend           string    `json:"trend"`
	NextReviewAt    time.Time `json:"next_review_at"`
	DaysUntilReview int       `json:"days_until_review"`
}
