package store

import (
	"sort"
	"sync"
	"time"

	"germplasm-service/internal/domain"
)

type MemoryStore struct {
	mu        sync.RWMutex
	batches   map[string]domain.Batch
	freezers  map[string]domain.Freezer
	positions map[string]domain.StoragePosition
	tests     map[string]domain.ViabilityTest
	plans     map[string]domain.RotationPlan
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		batches:   make(map[string]domain.Batch),
		freezers:  make(map[string]domain.Freezer),
		positions: make(map[string]domain.StoragePosition),
		tests:     make(map[string]domain.ViabilityTest),
		plans:     make(map[string]domain.RotationPlan),
	}
}

func storedQuantity(b domain.Batch) int {
	return b.Quantity + b.RetainedQuantity
}

func (m *MemoryStore) CreateBatch(b domain.Batch) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.batches[b.ID]; exists {
		return domain.ErrConflict
	}
	m.batches[b.ID] = b
	return nil
}

func (m *MemoryStore) GetBatch(id string) (domain.Batch, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	b, ok := m.batches[id]
	if !ok {
		return domain.Batch{}, domain.ErrNotFound
	}
	return b, nil
}

func (m *MemoryStore) UpdateBatch(b domain.Batch) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.batches[b.ID]; !exists {
		return domain.ErrNotFound
	}
	m.batches[b.ID] = b
	return nil
}

func (m *MemoryStore) ListBatches() ([]domain.Batch, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]domain.Batch, 0, len(m.batches))
	for _, b := range m.batches {
		out = append(out, b)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (m *MemoryStore) CreateFreezer(f domain.Freezer) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.freezers[f.ID]; exists {
		return domain.ErrConflict
	}
	m.freezers[f.ID] = f
	return nil
}

func (m *MemoryStore) GetFreezer(id string) (domain.Freezer, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	f, ok := m.freezers[id]
	if !ok {
		return domain.Freezer{}, domain.ErrNotFound
	}
	return f, nil
}

func (m *MemoryStore) ListFreezers() ([]domain.Freezer, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]domain.Freezer, 0, len(m.freezers))
	for _, f := range m.freezers {
		out = append(out, f)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (m *MemoryStore) CreateStoragePosition(p domain.StoragePosition) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.positions[p.ID]; exists {
		return domain.ErrConflict
	}
	m.positions[p.ID] = p
	return nil
}

func (m *MemoryStore) GetStoragePosition(id string) (domain.StoragePosition, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	p, ok := m.positions[id]
	if !ok {
		return domain.StoragePosition{}, domain.ErrNotFound
	}
	return p, nil
}

func (m *MemoryStore) UpdateStoragePosition(p domain.StoragePosition) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.positions[p.ID]; !exists {
		return domain.ErrNotFound
	}
	m.positions[p.ID] = p
	return nil
}

func (m *MemoryStore) ListStoragePositions() ([]domain.StoragePosition, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]domain.StoragePosition, 0, len(m.positions))
	for _, p := range m.positions {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (m *MemoryStore) CreateViabilityTest(v domain.ViabilityTest) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.tests[v.ID]; exists {
		return domain.ErrConflict
	}
	m.tests[v.ID] = v
	return nil
}

func (m *MemoryStore) ListViabilityTestsByBatch(batchID string) ([]domain.ViabilityTest, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var out []domain.ViabilityTest
	for _, v := range m.tests {
		if v.BatchID == batchID {
			out = append(out, v)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].TestedAt.Before(out[j].TestedAt) })
	return out, nil
}

func (m *MemoryStore) CreateRotationPlan(rp domain.RotationPlan) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.plans[rp.ID]; exists {
		return domain.ErrConflict
	}
	m.plans[rp.ID] = rp
	return nil
}

func (m *MemoryStore) GetRotationPlan(id string) (domain.RotationPlan, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	rp, ok := m.plans[id]
	if !ok {
		return domain.RotationPlan{}, domain.ErrNotFound
	}
	return rp, nil
}

func (m *MemoryStore) UpdateRotationPlan(rp domain.RotationPlan) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.plans[rp.ID]; !exists {
		return domain.ErrNotFound
	}
	m.plans[rp.ID] = rp
	return nil
}

func (m *MemoryStore) ListRotationPlansByBatch(batchID string) ([]domain.RotationPlan, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var out []domain.RotationPlan
	for _, rp := range m.plans {
		if rp.BatchID == batchID {
			out = append(out, rp)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (m *MemoryStore) PlaceBatch(batchID, storageID string, now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	b, ok := m.batches[batchID]
	if !ok {
		return domain.ErrNotFound
	}
	if b.Status != domain.BatchStatusQuarantine {
		return domain.ErrPreconditionFailed
	}
	p, ok := m.positions[storageID]
	if !ok {
		return domain.ErrNotFound
	}
	f, ok := m.freezers[p.FreezerID]
	if !ok {
		return domain.ErrNotFound
	}
	if f.Zone != b.RequiredZone || p.Used+storedQuantity(b) > p.Capacity {
		return domain.ErrConflict
	}

	p.Used += storedQuantity(b)
	b.StorageID = storageID
	b.Status = domain.BatchStatusStored
	b.UpdatedAt = now
	m.positions[p.ID] = p
	m.batches[b.ID] = b
	return nil
}

func (m *MemoryStore) AddViabilityTest(v domain.ViabilityTest) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, exists := m.tests[v.ID]; exists {
		return domain.ErrConflict
	}
	b, ok := m.batches[v.BatchID]
	if !ok {
		return domain.ErrNotFound
	}
	if b.Status != domain.BatchStatusStored {
		return domain.ErrPreconditionFailed
	}
	if v.SampleCount <= 0 || v.ConsumedCount < 0 || v.RetainedCount < 0 ||
		v.ConsumedCount+v.RetainedCount != v.SampleCount {
		return domain.ErrInvalidInput
	}
	if v.SampleCount > b.Quantity {
		return domain.ErrPreconditionFailed
	}
	p, ok := m.positions[b.StorageID]
	if !ok {
		return domain.ErrNotFound
	}
	if p.Used < v.ConsumedCount {
		return domain.ErrPreconditionFailed
	}

	b.Quantity -= v.SampleCount
	b.RetainedQuantity += v.RetainedCount
	b.UpdatedAt = v.TestedAt
	p.Used -= v.ConsumedCount
	m.tests[v.ID] = v
	m.batches[b.ID] = b
	m.positions[p.ID] = p
	return nil
}

func (m *MemoryStore) ScheduleRotation(rp domain.RotationPlan, now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, exists := m.plans[rp.ID]; exists {
		return domain.ErrConflict
	}
	b, ok := m.batches[rp.BatchID]
	if !ok {
		return domain.ErrNotFound
	}
	if b.Status != domain.BatchStatusStored || b.StorageID == "" {
		return domain.ErrPreconditionFailed
	}
	if rp.TargetStorageID == "" || rp.TargetStorageID == b.StorageID || !rp.PlannedAt.After(now) {
		return domain.ErrInvalidInput
	}
	p, ok := m.positions[rp.TargetStorageID]
	if !ok {
		return domain.ErrNotFound
	}
	f, ok := m.freezers[p.FreezerID]
	if !ok {
		return domain.ErrNotFound
	}
	if f.Zone != b.RequiredZone || p.Used+storedQuantity(b) > p.Capacity {
		return domain.ErrConflict
	}

	// 排期只记录任务并校验可行性：批次位置不变，原储位释放与目标储位占用
	// 在执行迁移时原子完成。提前切换 StorageID 会导致详情立刻显示目标储位、
	// 原储位却仍占用，且执行时因 StorageID 已等于目标而前置状态不满足。
	b.Status = domain.BatchStatusRotationScheduled
	b.UpdatedAt = now
	m.plans[rp.ID] = rp
	m.batches[b.ID] = b
	return nil
}

func (m *MemoryStore) ExecuteRotation(planID string, now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	rp, ok := m.plans[planID]
	if !ok {
		return domain.ErrNotFound
	}
	if rp.Status != domain.RotationStatusPending || now.Before(rp.PlannedAt) {
		return domain.ErrPreconditionFailed
	}
	b, ok := m.batches[rp.BatchID]
	if !ok {
		return domain.ErrNotFound
	}
	if b.Status != domain.BatchStatusRotationScheduled || b.StorageID == "" || b.StorageID == rp.TargetStorageID {
		return domain.ErrPreconditionFailed
	}
	oldPos, ok := m.positions[b.StorageID]
	if !ok {
		return domain.ErrNotFound
	}
	targetPos, ok := m.positions[rp.TargetStorageID]
	if !ok {
		return domain.ErrNotFound
	}
	targetFreezer, ok := m.freezers[targetPos.FreezerID]
	if !ok {
		return domain.ErrNotFound
	}
	quantity := storedQuantity(b)
	if targetFreezer.Zone != b.RequiredZone || targetPos.Used+quantity > targetPos.Capacity {
		return domain.ErrConflict
	}
	if oldPos.Used < quantity {
		return domain.ErrPreconditionFailed
	}

	oldPos.Used -= quantity
	targetPos.Used += quantity
	b.StorageID = rp.TargetStorageID
	b.Status = domain.BatchStatusStored
	b.UpdatedAt = now
	rp.Status = domain.RotationStatusCompleted
	rp.CompletedAt = &now
	m.positions[oldPos.ID] = oldPos
	m.positions[targetPos.ID] = targetPos
	m.batches[b.ID] = b
	m.plans[rp.ID] = rp
	return nil
}
