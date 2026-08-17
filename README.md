# 林木种质冷藏轮换服务

本服务用于管理林木种质批次、冷藏柜、储位、活力检测与轮换计划，提供标准库 HTTP JSON API 和线程安全内存存储。

## 功能概览

- 批次入位：将待入位批次放入匹配温区且有剩余容量的储位。
- 活力检测：对已入位批次进行抽样检测，支持消耗样本与留样，保证库存与留样量一致。
- 轮换计划：为已入位批次生成迁移到其他储位的计划。
- 执行迁移：在计划时间之后原子完成原储位释放与目标储位占用。
- 风险清单：按活力趋势、复检期限和批次号稳定排序，列出临近复检或活力下降的批次。

## 目录结构

```
cmd/germplasm-service/main.go    # 服务入口
internal/domain/                  # 领域实体与错误
internal/clock/                   # 可注入时钟
internal/store/                   # 线程安全内存存储
internal/service/                 # 业务逻辑
internal/httpapi/                 # HTTP JSON API
```

## 构建与运行

要求 Go 1.26.5，`GOTOOLCHAIN=local`。

```bash
go build ./...
go test ./...
go test -race ./...
go vet ./...

# 启动服务
GOTOOLCHAIN=local go run ./cmd/germplasm-service
```

服务默认监听 `:8080`。

## API 示例

### 创建冷藏柜

```bash
curl -X POST http://localhost:8080/freezers \
  -H 'Content-Type: application/json' \
  -d '{"id":"freezer-1","name":"超低温柜A","zone":"-80°C"}'
```

### 创建储位

```bash
curl -X POST http://localhost:8080/storage-positions \
  -H 'Content-Type: application/json' \
  -d '{"id":"pos-1","freezer_id":"freezer-1","label":"A-01","capacity":200}'
```

### 创建批次

```bash
curl -X POST http://localhost:8080/batches \
  -H 'Content-Type: application/json' \
  -d '{"id":"batch-1","species":"杉木","required_zone":"-80°C","quantity":100}'
```

### 批次入位

```bash
curl -X POST http://localhost:8080/batches/batch-1/place \
  -H 'Content-Type: application/json' \
  -d '{"storage_id":"pos-1"}'
```

### 活力检测

```bash
curl -X POST http://localhost:8080/batches/batch-1/viability-tests \
  -H 'Content-Type: application/json' \
  -d '{"sample_count":10,"consumed_count":8,"retained_count":2,"viability":92.5}'
```

### 创建轮换计划

```bash
curl -X POST http://localhost:8080/batches/batch-1/rotation-plans \
  -H 'Content-Type: application/json' \
  -d '{"target_storage_id":"pos-2","planned_at":"2025-01-01T00:00:00Z"}'
```

### 执行迁移

```bash
curl -X POST http://localhost:8080/rotation-plans/plan-1/execute
```

### 查询风险清单

```bash
curl http://localhost:8080/risk-items
```

## 容器说明

仓库中已提供 `Dockerfile`、`benzhi.Dockerfile`、`.dockerignore`、`build_docker.sh`、`build_benzhi_docker.sh`，支持在无网络环境下构建 linux/amd64 与 linux/arm64 镜像。请直接使用这些固定文件，无需修改。

## 测试覆盖

测试覆盖连续业务链（创建批次 → 入位 → 检测 → 生成轮换计划 → 执行迁移）、迁移失败回滚、储位容量与温区复合约束、检测样本数约束、库存与留样一致性以及风险清单排序。
