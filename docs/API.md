# 接口与业务规则

服务使用标准库 HTTP JSON API，默认监听 `:8080`。所有时间使用 RFC3339，错误响应为 `{"error":"原因"}`。

## 基础资源

- `POST /freezers`：创建冷藏柜，`name` 和 `zone` 必填。
- `GET /freezers`：按编号稳定返回冷藏柜。
- `POST /storage-positions`：创建储位，容量表示可存放的种质库存量，必须为正数。
- `GET /storage-positions`：按编号稳定返回储位及已用容量。
- `POST /batches`：创建隔离状态的种质批次，树种、温区和库存量必填。
- `GET /batches`、`GET /batches/{id}`：查询批次当前库存、留样量、状态和储位。

## 检测与轮换

- `POST /batches/{id}/place`：将隔离批次放入储位。冷藏柜温区必须匹配，且剩余容量必须容纳该批次全部库存；失败时批次和储位均保持不变。
- `POST /batches/{id}/viability-tests`：记录活力检测。`sample_count` 必须等于 `consumed_count` 与 `retained_count` 之和，且不能超过当前库存；检测记录、库存扣减和留样增加原子提交。
- `GET /batches/{id}/viability-tests`：按检测时间返回该批次的检测历史。
- `POST /batches/{id}/rotation-plans`：为已入位批次创建未来轮换计划，目标储位不能与当前储位相同，并在创建时校验温区和容量。
- `POST /rotation-plans/{id}/execute`：到达计划时间后执行迁移。执行时会再次校验目标容量，原储位释放、目标储位占用、批次位置和计划状态原子提交。

## 风险清单

`GET /risk-items` 只返回活力下降或距离复检不超过 30 天的批次。结果先按活力趋势排列，再按复检期限和批次号稳定排序；没有检测记录的批次以创建时间加 180 天作为首次复检期限。
