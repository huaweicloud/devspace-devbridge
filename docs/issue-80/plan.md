# Issue #80 · `devbridge delete` 删除确认 — 实施计划

## 目标

为单隧道删除增加删除前确认：交互式默认拒绝即中止，`--yes/-y` 跳过确认，非交互且无 `--yes` 安全失败；删除成功后仍只按 ID 清理默认隧道。

## 与 Spec 的差异（实施前核对）

| Spec 假设 | 实际基线（`master`, 分支 `feat/issue-80`） | 处理 |
|-----------|------------------------------------------|------|
| `cli/cmd/confirm.go` 的 `confirmOrAbort` 已存在，可直接复用 | 该文件只存在于未合入的 PR #52（`feat/issue-45`），`master` 上不存在；`deleteAllCmd` 也尚无确认 | 本 PR 以与 #52 一致的语义引入 `confirmOrAbort`（`cli/cmd/confirm.go`），供 `deleteCmd` 使用；#52 合入时该文件为 add/add 冲突，取任一版本即可（语义一致） |
| `newSDKClient` 可直接替换用于测试 | `master` 上是函数 | 改为包级变量（与 #52 相同的 4 行改动），测试注入指向 test server 的客户端 |
| `deleteAllCmd` 已注册 `--yes`、i18n 已有 `FlagYes` | 均不存在 | 本 PR 只补 `deleteCmd` 所需的 i18n key；`ConfirmNonInteractive` 采用通用措辞，兼容后续 `delete-all` 复用 |

> 该差异已在 PR 描述与 Issue 评论中同步，避免 QA 按 Spec 字面判定“未复用既有 confirm.go”。

## 改动清单

| 文件 | 改动 |
|------|------|
| `cli/cmd/confirm.go` | 新增 `confirmOrAbort(cmd, flagNameYes, prompt)`：`--yes` 直接放行；非 TTY 拒绝并提示 `--yes`；交互式仅 `y/yes` 放行，其余（含空行/EOF）中止 |
| `cli/cmd/tunnel.go` | `deleteCmd.RunE` 在解析出 `tunnelID` 后、创建客户端前确认，提示包含实际 ID（含无参数解析出的默认隧道）；`init()` 注册 `--yes/-y` |
| `cli/cmd/auth.go` | `newSDKClient` 改为包级变量（测试可注入） |
| `cli/internal/i18n/messages.go` | `TunnelMessages` 新增 `FlagYes`/`ConfirmDelete`/`DeleteAborted`/`ConfirmNonInteractive` |
| `cli/internal/i18n/translations.go` | 上述 key 的中英文文案；`ConfirmNonInteractive` 为通用措辞 |
| `cli/cmd/tunnel_delete_test.go` | 回归用例（见下表） |

## 回归用例矩阵

| 用例 | 断言 |
|------|------|
| 交互式 `n` | 返回中止错误，DELETE 调用 0 次，默认隧道保留，提示含 ID |
| 交互式空行 | 同上（中止） |
| 交互式 `y` | 删除成功，DELETE 调用 1 次且 ID 正确 |
| 非 TTY 无 `--yes` | 返回错误且含 `--yes` 提示，DELETE 0 次 |
| `--yes` / `-y` | 跳过确认并删除；`--yes` 注册短选项 `y` |
| 无参数 + 默认隧道 + 拒绝 | 提示展示解析出的默认隧道 ID，DELETE 0 次，默认隧道保留 |
| 无参数 + 默认隧道 + `--yes` | 删除成功并清理默认隧道配置 |
| 删除失败（403） | 返回错误，默认隧道配置保留 |

## 验证

```bash
cd cli
go test ./...        # 全量
go vet ./...         # 静态检查
go build ./...
gofmt -l cmd/        # 新增/修改文件无输出（既有 internal/config 文件历史未格式化，未触碰）
```

## 范围外

- `port delete` 的同类确认（Issue 备注为可选项，建议单独 Issue）。
- `delete-all` 既有行为（#45 / PR #52 覆盖）。
- 服务端 API / Go SDK 变更。