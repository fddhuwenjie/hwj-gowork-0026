package service

import (
	"errors"
	"fmt"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"germplasm-service/internal/clock"
	"germplasm-service/internal/domain"
	"germplasm-service/internal/store"
)

const reviewPeriod = 180 * 24 * time.Hour

type Service struct {
	store store.Store
	clock clock.Clock
	seq   int64
	mu    sync.Mutex
}

func NewService(st store.Store, clk clock.Clock) *Service {
	return &Service{store: st, clock: clk}
}

func (s *Service) nextID(prefix string) string {
	n := atomic.AddInt64(&s.seq, 1)
	return fmt.Sprintf("%s-%d", prefix, n)
}

func (s *Service) nextBatchID() (string, error) {
	for {
		id := s.nextID("batch")
		if _, err := s.store.GetBatch(id); errors.Is(err, domain.ErrNotFound) {
			return id, nil
		} else if err != nil {
			return "", err
		}
	}
}

func (s *Service) nextFreezerID() (string, error) {
	for {
		id := s.nextID("freezer")
		if _, err := s.store.GetFreezer(id); errors.Is(err, domain.ErrNotFound) {
			return id, nil
		} else if err != nil {
			return "", err
		}
	}
}

func (s *Service) nextStorageID() (string, error) {
	for {
		id := s.nextID("pos")
		if _, err := s.store.GetStoragePosition(id); errors.Is(err, domain.ErrNotFound) {
			return id, nil
		} else if err != nil {
			return "", err
		}
	}
}

func (s *Service) CreateBatch(id, species, requiredZone string, quantity int) (domain.Batch, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if quantity <= 0 || species == "" {
		return domain.Batch{}, domain.ErrInvalidInput
	}
	if requiredZone == "" {
		return domain.Batch{}, domain.ErrInvalidInput
	}
	if id == "" {
		var err error
		id, err = s.nextBatchID()
		if err != nil {
			return domain.Batch{}, err
		}
	}
	now := s.clock.Now()
	b := domain.Batch{
		ID:           id,
		Species:      species,
		RequiredZone: requiredZone,
		Quantity:     quantity,
		Status:       domain.BatchStatusQuarantine,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if err := s.store.CreateBatch(b); err != nil {
		return domain.Batch{}, err
	}
	return b, nil
}

func (s *Service) PlaceBatch(batchID, storageID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.store.PlaceBatch(batchID, storageID, s.clock.Now())
}

func (s *Service) AddViabilityTest(batchID string, sampleCount, consumedCount, retainedCount int, viability float64, notes string) (domain.ViabilityTest, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	b, err := s.store.GetBatch(batchID)
	if err != nil {
		return domain.ViabilityTest{}, err
	}
	if b.Status != domain.BatchStatusStored {
		return domain.ViabilityTest{}, domain.ErrPreconditionFailed
	}
	if sampleCount <= 0 || consumedCount < 0 || retainedCount < 0 {
		return domain.ViabilityTest{}, domain.ErrInvalidInput
	}
	if consumedCount+retainedCount != sampleCount {
		return domain.ViabilityTest{}, domain.ErrInvalidInput
	}
	if sampleCount > b.Quantity {
		return domain.ViabilityTest{}, domain.ErrPreconditionFailed
	}
	if viability < 0 || viability > 100 {
		return domain.ViabilityTest{}, domain.ErrInvalidInput
	}

	now := s.clock.Now()
	v := domain.ViabilityTest{
		ID:            s.nextID("viab"),
		BatchID:       batchID,
		TestedAt:      now,
		SampleCount:   sampleCount,
		ConsumedCount: consumedCount,
		RetainedCount: retainedCount,
		Viability:     viability,
		Notes:         notes,
	}
	if err := s.store.AddViabilityTest(v); err != nil {
		return domain.ViabilityTest{}, err
	}
	return v, nil
}

func (s *Service) CreateRotationPlan(batchID, targetStorageID string, plannedAt time.Time) (domain.RotationPlan, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	b, err := s.store.GetBatch(batchID)
	if err != nil {
		return domain.RotationPlan{}, err
	}
	if b.Status != domain.BatchStatusStored {
		return domain.RotationPlan{}, domain.ErrPreconditionFailed
	}
	if targetStorageID == "" || targetStorageID == b.StorageID {
		return domain.RotationPlan{}, domain.ErrInvalidInput
	}
	if !plannedAt.After(s.clock.Now()) {
		return domain.RotationPlan{}, domain.ErrInvalidInput
	}

	rp := domain.RotationPlan{
		ID:              s.nextID("plan"),
		BatchID:         batchID,
		TargetStorageID: targetStorageID,
		PlannedAt:       plannedAt,
		Status:          domain.RotationStatusPending,
	}
	if err := s.store.ScheduleRotation(rp, s.clock.Now()); err != nil {
		return domain.RotationPlan{}, err
	}
	return rp, nil
}

func (s *Service) ExecuteRotationPlan(planID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.store.ExecuteRotation(planID, s.clock.Now())
}

func (s *Service) GetBatch(id string) (domain.Batch, error) {
	return s.store.GetBatch(id)
}

func (s *Service) ListBatches() ([]domain.Batch, error) {
	return s.store.ListBatches()
}

func (s *Service) ListFreezers() ([]domain.Freezer, error) {
	return s.store.ListFreezers()
}

func (s *Service) ListStoragePositions() ([]domain.StoragePosition, error) {
	return s.store.ListStoragePositions()
}

func (s *Service) CreateFreezer(id, name, zone string) (domain.Freezer, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if name == "" || zone == "" {
		return domain.Freezer{}, domain.ErrInvalidInput
	}
	if id == "" {
		var err error
		id, err = s.nextFreezerID()
		if err != nil {
			return domain.Freezer{}, err
		}
	}
	f := domain.Freezer{ID: id, Name: name, Zone: zone}
	if err := s.store.CreateFreezer(f); err != nil {
		return domain.Freezer{}, err
	}
	return f, nil
}

func (s *Service) CreateStoragePosition(id, freezerID, label string, capacity int) (domain.StoragePosition, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if capacity <= 0 || freezerID == "" || label == "" {
		return domain.StoragePosition{}, domain.ErrInvalidInput
	}
	if _, err := s.store.GetFreezer(freezerID); err != nil {
		return domain.StoragePosition{}, err
	}
	if id == "" {
		var err error
		id, err = s.nextStorageID()
		if err != nil {
			return domain.StoragePosition{}, err
		}
	}
	p := domain.StoragePosition{ID: id, FreezerID: freezerID, Label: label, Capacity: capacity}
	if err := s.store.CreateStoragePosition(p); err != nil {
		return domain.StoragePosition{}, err
	}
	return p, nil
}

func (s *Service) ListRiskItems() ([]domain.RiskItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	batches, err := s.store.ListBatches()
	if err != nil {
		return nil, err
	}
	now := s.clock.Now()
	var items []domain.RiskItem
	var historyWindow []domain.ViabilityTest
	for _, b := range batches {
		if b.Status != domain.BatchStatusStored && b.Status != domain.BatchStatusRotationScheduled {
			continue
		}
		currentTests, err := s.store.ListViabilityTestsByBatch(b.ID)
		if err != nil {
			return nil, err
		}
		historyWindow = append(historyWindow, currentTests...)
		tests := historyWindow
		item := domain.RiskItem{BatchID: b.ID, Species: b.Species}
		if pos, err := s.store.GetStoragePosition(b.StorageID); err == nil {
			if f, err := s.store.GetFreezer(pos.FreezerID); err == nil {
				item.CurrentZone = f.Zone
			}
		}
		if len(tests) == 0 {
			item.Trend = "unknown"
			item.NextReviewAt = b.CreatedAt.Add(reviewPeriod)
		} else {
			last := tests[len(tests)-1]
			item.LastViability = last.Viability
			item.NextReviewAt = last.TestedAt.Add(reviewPeriod)
			if len(tests) >= 2 {
				prev := tests[len(tests)-2]
				if last.Viability < prev.Viability {
					item.Trend = "declining"
				} else {
					item.Trend = "stable"
				}
			} else {
				item.Trend = "stable"
			}
		}
		item.DaysUntilReview = int(item.NextReviewAt.Sub(now).Hours() / 24)
		if item.Trend != "declining" && item.DaysUntilReview > 30 {
			continue
		}
		items = append(items, item)
	}

	trendOrder := map[string]int{"declining": 0, "stable": 1, "unknown": 2}
	sort.SliceStable(items, func(i, j int) bool {
		if trendOrder[items[i].Trend] != trendOrder[items[j].Trend] {
			return trendOrder[items[i].Trend] < trendOrder[items[j].Trend]
		}
		if !items[i].NextReviewAt.Equal(items[j].NextReviewAt) {
			return items[i].NextReviewAt.Before(items[j].NextReviewAt)
		}
		return items[i].BatchID < items[j].BatchID
	})
	return items, nil
}

func (s *Service) ListViabilityTestsByBatch(batchID string) ([]domain.ViabilityTest, error) {
	if _, err := s.store.GetBatch(batchID); err != nil {
		return nil, err
	}
	return s.store.ListViabilityTestsByBatch(batchID)
}
