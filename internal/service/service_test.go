package service

import (
	"errors"
	"testing"
	"time"

	"germplasm-service/internal/domain"
	"germplasm-service/internal/store"
)

type fakeClock struct {
	t time.Time
}

func (f *fakeClock) Now() time.Time          { return f.t }
func (f *fakeClock) Advance(d time.Duration) { f.t = f.t.Add(d) }

func setupService(t *testing.T, start time.Time) (*Service, *fakeClock, *store.MemoryStore) {
	t.Helper()
	st := store.NewMemoryStore()
	clk := &fakeClock{t: start}
	svc := NewService(st, clk)
	return svc, clk, st
}

func createFreezerAndPositions(t *testing.T, svc *Service) {
	t.Helper()
	if _, err := svc.CreateFreezer("fz1", "超低温柜A", "-80°C"); err != nil {
		t.Fatalf("create freezer: %v", err)
	}
	if _, err := svc.CreateFreezer("fz2", "超低温柜B", "-80°C"); err != nil {
		t.Fatalf("create freezer: %v", err)
	}
	if _, err := svc.CreateStoragePosition("pos1", "fz1", "A-01", 500); err != nil {
		t.Fatalf("create pos1: %v", err)
	}
	if _, err := svc.CreateStoragePosition("pos2", "fz2", "B-01", 500); err != nil {
		t.Fatalf("create pos2: %v", err)
	}
	if _, err := svc.CreateStoragePosition("pos3", "fz2", "B-02", 500); err != nil {
		t.Fatalf("create pos3: %v", err)
	}
}

func TestContinuousBusinessChain(t *testing.T) {
	start := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	svc, clk, _ := setupService(t, start)
	createFreezerAndPositions(t, svc)

	// 1. 创建批次
	batch, err := svc.CreateBatch("batch-1", "杉木", "-80°C", 100)
	if err != nil {
		t.Fatalf("create batch: %v", err)
	}
	if batch.Status != domain.BatchStatusQuarantine {
		t.Fatalf("initial status = %v", batch.Status)
	}

	// 2. 入位
	if err := svc.PlaceBatch(batch.ID, "pos1"); err != nil {
		t.Fatalf("place batch: %v", err)
	}
	b, _ := svc.GetBatch(batch.ID)
	if b.Status != domain.BatchStatusStored || b.StorageID != "pos1" {
		t.Fatalf("after place status=%v storage=%s", b.Status, b.StorageID)
	}
	pos1, _ := svc.store.GetStoragePosition("pos1")
	if pos1.Used != 100 {
		t.Fatalf("pos1 used = %d, want 100", pos1.Used)
	}

	// 3. 活力检测
	v, err := svc.AddViabilityTest(batch.ID, 10, 8, 2, 92.5, "首次")
	if err != nil {
		t.Fatalf("add viability test: %v", err)
	}
	if v.SampleCount != 10 || v.ConsumedCount != 8 || v.RetainedCount != 2 {
		t.Fatalf("unexpected test record: %+v", v)
	}
	b, _ = svc.GetBatch(batch.ID)
	if b.Quantity != 90 || b.RetainedQuantity != 2 {
		t.Fatalf("after test quantity=%d retained=%d, want 90,2", b.Quantity, b.RetainedQuantity)
	}

	// 4. 生成轮换计划
	plannedAt := start.Add(1 * time.Hour)
	rp, err := svc.CreateRotationPlan(batch.ID, "pos2", plannedAt)
	if err != nil {
		t.Fatalf("create rotation plan: %v", err)
	}
	b, _ = svc.GetBatch(batch.ID)
	if b.Status != domain.BatchStatusRotationScheduled {
		t.Fatalf("after plan status = %v", b.Status)
	}

	// 5. 执行迁移（推进时钟）
	clk.Advance(2 * time.Hour)
	if err := svc.ExecuteRotationPlan(rp.ID); err != nil {
		t.Fatalf("execute rotation: %v", err)
	}
	b, _ = svc.GetBatch(batch.ID)
	if b.Status != domain.BatchStatusStored || b.StorageID != "pos2" {
		t.Fatalf("after migration status=%v storage=%s", b.Status, b.StorageID)
	}
	pos1, _ = svc.store.GetStoragePosition("pos1")
	if pos1.Used != 0 {
		t.Fatalf("old pos used = %d, want 0", pos1.Used)
	}
	pos2, _ := svc.store.GetStoragePosition("pos2")
	if pos2.Used != 92 {
		t.Fatalf("target pos used = %d, want 92", pos2.Used)
	}
	rpAfter, _ := svc.store.GetRotationPlan(rp.ID)
	if rpAfter.Status != domain.RotationStatusCompleted || rpAfter.CompletedAt == nil {
		t.Fatalf("plan status after = %v", rpAfter.Status)
	}
	if rpAfter.CompletedAt.Before(plannedAt) {
		t.Fatalf("completion time before planned time")
	}
}

func TestMigrationRollbackOnTargetConflict(t *testing.T) {
	start := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	svc, _, _ := setupService(t, start)
	createFreezerAndPositions(t, svc)

	batch, _ := svc.CreateBatch("batch-1", "杉木", "-80°C", 100)
	if err := svc.PlaceBatch(batch.ID, "pos1"); err != nil {
		t.Fatalf("place: %v", err)
	}
	pos2, _ := svc.store.GetStoragePosition("pos2")
	pos2.Capacity = 50
	if err := svc.store.UpdateStoragePosition(pos2); err != nil {
		t.Fatal(err)
	}
	// 占用 pos2
	batch2, _ := svc.CreateBatch("batch-2", "马尾松", "-80°C", 50)
	if err := svc.PlaceBatch(batch2.ID, "pos2"); err != nil {
		t.Fatalf("place batch2: %v", err)
	}
	// 尝试为 batch1 创建到 pos2 的轮换计划（目标已满，应失败）
	plannedAt := start.Add(1 * time.Hour)
	_, err := svc.CreateRotationPlan(batch.ID, "pos2", plannedAt)
	if err == nil {
		t.Fatalf("expected error for occupied target, got nil")
	}
	// 验证状态不变
	b1, _ := svc.GetBatch(batch.ID)
	if b1.Status != domain.BatchStatusStored || b1.StorageID != "pos1" {
		t.Fatalf("batch1 state changed after failed plan: %+v", b1)
	}
	pos1, _ := svc.store.GetStoragePosition("pos1")
	pos2, _ = svc.store.GetStoragePosition("pos2")
	if pos1.Used != 100 || pos2.Used != 50 {
		t.Fatalf("position usage changed unexpectedly: pos1=%d pos2=%d", pos1.Used, pos2.Used)
	}

	// 再测试执行迁移时目标已满（批次1已计划到 pos3，但 pos3 被占用）
	// 先释放 pos2? 不必要，直接为 batch1 创建到 pos3 的计划，但先占用 pos3
	pos3, _ := svc.store.GetStoragePosition("pos3")
	pos3.Capacity = 10
	if err := svc.store.UpdateStoragePosition(pos3); err != nil {
		t.Fatal(err)
	}
	batch3, _ := svc.CreateBatch("batch-3", "杉木", "-80°C", 10)
	if err := svc.PlaceBatch(batch3.ID, "pos3"); err != nil {
		t.Fatalf("place batch3: %v", err)
	}
	// batch1 目前状态 stored，创建计划到 pos3（已满，应失败）
	_, err = svc.CreateRotationPlan(batch.ID, "pos3", start.Add(2*time.Hour))
	if err == nil {
		t.Fatalf("expected error for full target, got nil")
	}
	b1, _ = svc.GetBatch(batch.ID)
	if b1.Status != domain.BatchStatusStored || b1.StorageID != "pos1" {
		t.Fatalf("batch1 state changed after second failed plan")
	}
}

func TestInventoryConstraintAndRetentionConsistency(t *testing.T) {
	start := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	svc, _, _ := setupService(t, start)
	createFreezerAndPositions(t, svc)

	batch, _ := svc.CreateBatch("batch-1", "杉木", "-80°C", 30)
	if err := svc.PlaceBatch(batch.ID, "pos1"); err != nil {
		t.Fatalf("place: %v", err)
	}
	// 检测：sample=20, consumed=15, retained=5，但总库存只有30，应成功
	_, err := svc.AddViabilityTest(batch.ID, 20, 15, 5, 90, "")
	if err != nil {
		t.Fatalf("valid test failed: %v", err)
	}
	b, _ := svc.GetBatch(batch.ID)
	if b.Quantity != 10 || b.RetainedQuantity != 5 {
		t.Fatalf("quantity=%d retained=%d, want 10,5", b.Quantity, b.RetainedQuantity)
	}
	// 再次检测：sample=11 超过库存10，应失败
	_, err = svc.AddViabilityTest(batch.ID, 11, 10, 1, 85, "")
	if err == nil {
		t.Fatalf("expected error for exceeding inventory, got nil")
	}
	b, _ = svc.GetBatch(batch.ID)
	if b.Quantity != 10 || b.RetainedQuantity != 5 {
		t.Fatalf("state changed after failed test: quantity=%d retained=%d", b.Quantity, b.RetainedQuantity)
	}
	// 检测样本数不一致也应失败
	_, err = svc.AddViabilityTest(batch.ID, 5, 2, 2, 80, "")
	if err == nil {
		t.Fatalf("expected error for sample mismatch, got nil")
	}
}

func TestRiskSummarySorting(t *testing.T) {
	start := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	svc, clk, _ := setupService(t, start)
	createFreezerAndPositions(t, svc)

	// 创建三个批次，均入位到 pos1（容量1，需要多个储位或暂时忽略容量？
	// 为简单，依次将批次放入不同储位 pos1,pos2,pos3。但 pos3 已被占用？这里重新准备三个储位
	// 由于 createFreezerAndPositions 已创建 pos1,pos2,pos3，均为容量1，足够。
	b1, _ := svc.CreateBatch("batch-a", "杉木", "-80°C", 100)
	b2, _ := svc.CreateBatch("batch-b", "马尾松", "-80°C", 100)
	b3, _ := svc.CreateBatch("batch-c", "柏木", "-80°C", 100)
	if err := svc.PlaceBatch(b1.ID, "pos1"); err != nil {
		t.Fatalf("place b1: %v", err)
	}
	if err := svc.PlaceBatch(b2.ID, "pos2"); err != nil {
		t.Fatalf("place b2: %v", err)
	}
	if err := svc.PlaceBatch(b3.ID, "pos3"); err != nil {
		t.Fatalf("place b3: %v", err)
	}

	// 为 b1 添加两次检测：第一次90，第二次85（下降）
	if _, err := svc.AddViabilityTest(b1.ID, 5, 4, 1, 90, ""); err != nil {
		t.Fatalf("test b1 first: %v", err)
	}
	clk.Advance(30 * 24 * time.Hour)
	if _, err := svc.AddViabilityTest(b1.ID, 5, 4, 1, 85, ""); err != nil {
		t.Fatalf("test b1 second: %v", err)
	}
	// b2 一次检测，活力80，趋势stable，复检期限较近（在30天前检测？实际会按检测时间+180天）
	clk.Advance(-20 * 24 * time.Hour) // 回到 start+10天？
	// 重新设置：使用不同检测时间
	// 简便起见，我们直接操纵时钟进行不同检测
	start2 := start.Add(10 * 24 * time.Hour)
	clk.t = start2
	if _, err := svc.AddViabilityTest(b2.ID, 5, 4, 1, 80, ""); err != nil {
		t.Fatalf("test b2: %v", err)
	}
	// b3 无检测，将时钟推进到复检期前 25 天，使它进入风险清单。
	clk.t = start.Add(160 * 24 * time.Hour)
	items, err := svc.ListRiskItems()
	if err != nil {
		t.Fatalf("list risk: %v", err)
	}
	if len(items) != 3 {
		t.Fatalf("risk items len = %d, want 3", len(items))
	}
	// 预期排序：declining 优先 -> b1；stable 其次 -> b2；unknown 最后 -> b3
	if items[0].BatchID != "batch-a" || items[0].Trend != "declining" {
		t.Fatalf("first item = %+v", items[0])
	}
	if items[1].BatchID != "batch-b" || items[1].Trend != "stable" {
		t.Fatalf("second item = %+v", items[1])
	}
	if items[2].BatchID != "batch-c" || items[2].Trend != "unknown" {
		t.Fatalf("third item = %+v", items[2])
	}
	// 在 declining 内部，若有两个 declining，按复检期限升序，再批次号
	// 这里仅一个 declining，验证批次号相同时稳定性（可略）
}

func TestCapacityUsesInventoryAndFailedPlacementIsAtomic(t *testing.T) {
	start := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	svc, _, _ := setupService(t, start)
	if _, err := svc.CreateFreezer("fz", "冷藏柜", "-80°C"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateStoragePosition("pos", "fz", "A-01", 100); err != nil {
		t.Fatal(err)
	}
	first, _ := svc.CreateBatch("batch-a", "杉木", "-80°C", 60)
	second, _ := svc.CreateBatch("batch-b", "云杉", "-80°C", 50)
	if err := svc.PlaceBatch(first.ID, "pos"); err != nil {
		t.Fatal(err)
	}
	if err := svc.PlaceBatch(second.ID, "pos"); err == nil {
		t.Fatal("expected capacity conflict")
	}
	position, _ := svc.store.GetStoragePosition("pos")
	unchanged, _ := svc.GetBatch(second.ID)
	if position.Used != 60 || unchanged.Status != domain.BatchStatusQuarantine || unchanged.StorageID != "" {
		t.Fatalf("failed placement changed state: position=%+v batch=%+v", position, unchanged)
	}
}

func TestExecutionCapacityConflictLeavesRotationStateUnchanged(t *testing.T) {
	start := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	svc, clk, _ := setupService(t, start)
	if _, err := svc.CreateFreezer("fz", "冷藏柜", "-80°C"); err != nil {
		t.Fatal(err)
	}
	for id, capacity := range map[string]int{"source": 100, "target": 150} {
		if _, err := svc.CreateStoragePosition(id, "fz", id, capacity); err != nil {
			t.Fatal(err)
		}
	}
	moving, _ := svc.CreateBatch("moving", "杉木", "-80°C", 100)
	if err := svc.PlaceBatch(moving.ID, "source"); err != nil {
		t.Fatal(err)
	}
	plan, err := svc.CreateRotationPlan(moving.ID, "target", start.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	occupier, _ := svc.CreateBatch("occupier", "云杉", "-80°C", 60)
	if err := svc.PlaceBatch(occupier.ID, "target"); err != nil {
		t.Fatal(err)
	}
	clk.Advance(2 * time.Hour)
	if err := svc.ExecuteRotationPlan(plan.ID); err == nil {
		t.Fatal("expected execution capacity conflict")
	}
	afterBatch, _ := svc.GetBatch(moving.ID)
	afterPlan, _ := svc.store.GetRotationPlan(plan.ID)
	source, _ := svc.store.GetStoragePosition("source")
	target, _ := svc.store.GetStoragePosition("target")
	if afterBatch.Status != domain.BatchStatusRotationScheduled || afterBatch.StorageID != "source" ||
		afterPlan.Status != domain.RotationStatusPending || source.Used != 100 || target.Used != 60 {
		t.Fatalf("failed execution changed state: batch=%+v plan=%+v source=%+v target=%+v", afterBatch, afterPlan, source, target)
	}
}

// TestExecuteRotationRejectsBeforePlannedTime reproduces the reported bug where
// a rotation plan scheduled hours ahead could be executed after only minutes,
// completing the migration before the planned time. The plan time must gate
// execution; nothing may advance until now >= PlannedAt.
func TestExecuteRotationRejectsBeforePlannedTime(t *testing.T) {
	start := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	svc, clk, _ := setupService(t, start)
	createFreezerAndPositions(t, svc)

	batch, _ := svc.CreateBatch("batch-1", "杉木", "-80°C", 100)
	if err := svc.PlaceBatch(batch.ID, "pos1"); err != nil {
		t.Fatalf("place batch: %v", err)
	}

	// 计划时刻为 2 小时之后
	plannedAt := start.Add(2 * time.Hour)
	rp, err := svc.CreateRotationPlan(batch.ID, "pos2", plannedAt)
	if err != nil {
		t.Fatalf("create rotation plan: %v", err)
	}

	// 仅过半小时即尝试执行：必须被拒绝，且不推进任何状态
	clk.Advance(30 * time.Minute)
	if err := svc.ExecuteRotationPlan(rp.ID); !errors.Is(err, domain.ErrPreconditionFailed) {
		t.Fatalf("execute before planned time: err = %v, want ErrPreconditionFailed", err)
	}
	b, _ := svc.GetBatch(batch.ID)
	if b.Status != domain.BatchStatusRotationScheduled || b.StorageID != "pos1" {
		t.Fatalf("state advanced before planned time: status=%v storage=%s", b.Status, b.StorageID)
	}
	pos1, _ := svc.store.GetStoragePosition("pos1")
	pos2, _ := svc.store.GetStoragePosition("pos2")
	if pos1.Used != 100 || pos2.Used != 0 {
		t.Fatalf("positions changed before planned time: pos1=%d pos2=%d", pos1.Used, pos2.Used)
	}
	rpAfter, _ := svc.store.GetRotationPlan(rp.ID)
	if rpAfter.Status != domain.RotationStatusPending || rpAfter.CompletedAt != nil {
		t.Fatalf("plan advanced before planned time: status=%v completedAt=%v", rpAfter.Status, rpAfter.CompletedAt)
	}

	// 到达计划时刻后执行应正常成功
	clk.Advance(90 * time.Minute) // now = start + 2h == plannedAt
	if err := svc.ExecuteRotationPlan(rp.ID); err != nil {
		t.Fatalf("execute at planned time: %v", err)
	}
	b, _ = svc.GetBatch(batch.ID)
	if b.Status != domain.BatchStatusStored || b.StorageID != "pos2" {
		t.Fatalf("after migration status=%v storage=%s", b.Status, b.StorageID)
	}
	pos1, _ = svc.store.GetStoragePosition("pos1")
	pos2, _ = svc.store.GetStoragePosition("pos2")
	if pos1.Used != 0 || pos2.Used != 100 {
		t.Fatalf("positions after migration: pos1=%d pos2=%d", pos1.Used, pos2.Used)
	}
	rpAfter, _ = svc.store.GetRotationPlan(rp.ID)
	if rpAfter.Status != domain.RotationStatusCompleted || rpAfter.CompletedAt == nil {
		t.Fatalf("plan not completed: status=%v completedAt=%v", rpAfter.Status, rpAfter.CompletedAt)
	}
	if rpAfter.CompletedAt.Before(plannedAt) {
		t.Fatalf("completion time %v before planned time %v", *rpAfter.CompletedAt, plannedAt)
	}
}

func TestRiskItemsExcludeHealthyBatchesOutsideReviewWindow(t *testing.T) {
	start := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	svc, _, _ := setupService(t, start)
	if _, err := svc.CreateFreezer("fz", "冷藏柜", "-80°C"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateStoragePosition("pos", "fz", "A-01", 100); err != nil {
		t.Fatal(err)
	}
	batch, _ := svc.CreateBatch("healthy", "杉木", "-80°C", 50)
	if err := svc.PlaceBatch(batch.ID, "pos"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddViabilityTest(batch.ID, 5, 4, 1, 90, ""); err != nil {
		t.Fatal(err)
	}
	items, err := svc.ListRiskItems()
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 0 {
		t.Fatalf("healthy batch was listed as risk: %+v", items)
	}
}

func TestGeneratedIDsSkipExistingExplicitIDs(t *testing.T) {
	start := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	svc, _, _ := setupService(t, start)
	if _, err := svc.CreateBatch("batch-1", "杉木", "-80°C", 10); err != nil {
		t.Fatal(err)
	}
	autoBatch, err := svc.CreateBatch("", "云杉", "-80°C", 10)
	if err != nil || autoBatch.ID == "batch-1" {
		t.Fatalf("automatic batch id collided: batch=%+v err=%v", autoBatch, err)
	}
	if _, err := svc.CreateFreezer("freezer-3", "冷藏柜一", "-80°C"); err != nil {
		t.Fatal(err)
	}
	autoFreezer, err := svc.CreateFreezer("", "冷藏柜二", "-80°C")
	if err != nil || autoFreezer.ID == "freezer-3" {
		t.Fatalf("automatic freezer id collided: freezer=%+v err=%v", autoFreezer, err)
	}
	if _, err := svc.CreateStoragePosition("pos-5", autoFreezer.ID, "A-01", 20); err != nil {
		t.Fatal(err)
	}
	autoPosition, err := svc.CreateStoragePosition("", autoFreezer.ID, "A-02", 20)
	if err != nil || autoPosition.ID == "pos-5" {
		t.Fatalf("automatic position id collided: position=%+v err=%v", autoPosition, err)
	}
}
