package store

import (
	"time"

	"germplasm-service/internal/domain"
)

type Store interface {
	CreateBatch(b domain.Batch) error
	GetBatch(id string) (domain.Batch, error)
	UpdateBatch(b domain.Batch) error
	ListBatches() ([]domain.Batch, error)

	CreateFreezer(f domain.Freezer) error
	GetFreezer(id string) (domain.Freezer, error)
	ListFreezers() ([]domain.Freezer, error)

	CreateStoragePosition(p domain.StoragePosition) error
	GetStoragePosition(id string) (domain.StoragePosition, error)
	UpdateStoragePosition(p domain.StoragePosition) error
	ListStoragePositions() ([]domain.StoragePosition, error)

	CreateViabilityTest(v domain.ViabilityTest) error
	ListViabilityTestsByBatch(batchID string) ([]domain.ViabilityTest, error)

	CreateRotationPlan(rp domain.RotationPlan) error
	GetRotationPlan(id string) (domain.RotationPlan, error)
	UpdateRotationPlan(rp domain.RotationPlan) error
	ListRotationPlansByBatch(batchID string) ([]domain.RotationPlan, error)

	PlaceBatch(batchID, storageID string, now time.Time) error
	AddViabilityTest(v domain.ViabilityTest) error
	ScheduleRotation(rp domain.RotationPlan, now time.Time) error
	ExecuteRotation(planID string, now time.Time) error
}
