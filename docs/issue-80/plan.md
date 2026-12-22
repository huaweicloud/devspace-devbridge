# Issue #80 · `devbridge tunnel delete` 删除确认 — 实施计划

## 目标

为单隧道删除增加删除前确认：交互式默认拒绝即中止，`--yes/-y` 跳过确认，非交互且无 `--yes` 安全失败；删除成功后仍只按 ID 清理默认隧道，删除失败保留默认隧道配置。

## 实施基线核对（rebase 后）

| 项目                                                                | 基线 `develop`（`dbc9698`）实际状态                                                                                           | 本 PR 处理                                                                              |
| ------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------- |
| `cli/cmd/confirm.go`                                                | 已存在 `confirmOrAbort(cmd, flagNameYes, prompt)`、`confirmReader`、`confirmIsTTY`（#45 合入）                                | **直接复用，不再新增该文件**                                                            |
| `deleteAllCmd`                                                      | 已有 `confirmOrAbort(cmd, "yes", …)` 与 `--yes/-y` 注册                                                                       | 保持不动                                                                                |
| `cli/cmd/auth.go`                                                   | `newSDKClient` 已是包级变量                                                                                                   | 保持不动（不再重复改动）                                                                |
| i18n `FlagYes/ConfirmDeleteAll/DeleteAborted/ConfirmNonInteractive` | 已存在                                                                                                                        | 仅**新增** `ConfirmDelete`，并把 `ConfirmNonInteractive` 改为通用措辞（兼容单删与全删） |
| `cli/cmd/tunnel_test.go`                                            | 已有 `testHome`/`storeDefaultTunnel`/`loadDefaultTunnelOpt`/`redirectConfigServer`/`stubSDKClient`/`confirmReader` 等测试基建 | 新增测试**复用**上述基建，只补删除单隧道所需的服务端计数辅助函数                        |

> 上一版分支基于 `master(bb6e5a7)`，与 `develop` 分叉导致 add/add 冲突与 `delete-all` 确认回退风险；本版已 rebase 到 `develop` 快照 `dbc9698`，只保留 `deleteCmd` 确认与 `--yes/-y` 的增量。

## 改动清单

| 文件                                | 改动                                                                                                                                                             |
| ----------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `cli/cmd/tunnel.go`                 | `deleteCmd.RunE` 在解析出 `tunnelID` 后、创建客户端前调用 `confirmOrAbort`，提示包含实际 ID（含无参数解析出的默认隧道）；`init()` 为 `deleteCmd` 注册 `--yes/-y` |
| `cli/internal/i18n/messages.go`     | `TunnelMessages` 新增 `ConfirmDelete`                                                                                                                            |
| `cli/internal/i18n/translations.go` | `ConfirmDelete` 中英文文案；`ConfirmNonInteractive` 改为通用措辞                                                                                                 |
| `cli/cmd/tunnel_delete_test.go`     | 单删删除确认回归用例（复用 `tunnel_test.go` 基建）                                                                                                               |

## 回归用例矩阵

| 用例                        | 断言                                                   |
| --------------------------- | ------------------------------------------------------ |
| 交互式 `n`                  | 返回中止错误，DELETE 调用 0 次，提示含 ID              |
| 交互式空行                  | 中止，DELETE 调用 0 次                                 |
| 交互式 `y`                  | 删除成功，DELETE 调用 1 次且 ID 正确                   |
| 非 TTY 无 `--yes`           | 返回错误且含 `--yes` 提示，DELETE 0 次                 |
| `--yes` / `-y`              | 跳过确认并删除；`--yes` 注册短选项 `y`                 |
| 无参数 + 默认隧道 + 拒绝    | 提示展示解析出的默认隧道 ID，DELETE 0 次，默认隧道保留 |
| 无参数 + 默认隧道 + `--yes` | 删除成功并清理默认隧道配置                             |
| 删除失败（403）             | 返回错误，默认隧道配置保留                             |

## 回归保护（不回退 #45）

- `delete-all` 的 `confirmOrAbort` 调用与 `--yes/-y` 注册保持不变；
- i18n 不重复定义既有 key，`ConfirmNonInteractive` 措辞改动对 `delete-all` 语义仍成立；
- 既有 `tunnel_test.go` 中 `delete-all` 与 `confirmOrAbort` 用例不受影响。

## 验证

```bash
cd cli
go test ./...        # 全量
go vet ./...         # 静态检查
go build ./...
gofmt -l cmd/ internal/i18n/   # 新增/修改文件无输出
```

## 范围外

- `port delete` 的同类确认（Issue 备注为可选项，建议单独 Issue）。
- `delete-all` 既有行为（#45 覆盖）。
- 服务端 API / Go SDK 变更。
