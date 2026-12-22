# Issue #84 · `devbridge port delete` 删除确认 — 实施计划

## 目标

为端口删除 `devbridge port delete [tunnel-id] -p <port>` 增加删除前确认：交互式默认拒绝即中止，`--yes/-y` 跳过确认，非交互且无 `--yes` 安全失败；确认通过后才发起 `DeletePort`，仅删除成功后打印成功提示。

## 与 Spec 的差异（实施前核对）

| Spec 假设                                                   | 实际基线（`master` @ `bb6e5a7`，分支 `feat/issue-84`）                                              | 处理                                                                                                                                         |
| ----------------------------------------------------------- | --------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------- |
| `cli/cmd/confirm.go` 的 `confirmOrAbort` 已存在，可直接复用 | 该文件在 `master` 上不存在；PR #52（`feat/issue-45`）与 PR #81（`feat/issue-80`）各自新增，均未合入 | 本 PR 以同一语义自带一份 `confirmOrAbort`；任一先合入后，本 PR rebase 时丢弃重复的 `confirm.go`（实现一致）                                  |
| `newSDKClient` 可直接替换用于测试                           | `master` 上是函数                                                                                   | 改为包级变量（与 #81 同一处改动），测试注入指向 test server 的客户端                                                                         |
| 共享确认文案归属                                            | #81 落在 `Msg.Tunnel.*`                                                                             | 本 Issue 按 Spec 落 `Msg.Common`（通用措辞），端口提示语用 `Msg.Port.ConfirmDeletePort`——避免 `port delete` 的非交互报错出现「删除隧道」字样 |

> 差异已同步到 PR 描述与 Issue 评论，避免 QA 按 Spec 字面判定「未复用既有 confirm.go」。

## 改动清单

| 文件                                | 改动                                                                                                                                                                                           |
| ----------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `cli/cmd/confirm.go`                | 新增 `confirmOrAbort(cmd, flagNameYes, prompt)`：`--yes` 直接放行；非 TTY 拒绝并提示 `--yes`；交互式仅 `y/yes` 放行，其余（含空行/EOF）中止；`confirmIsTTY`/`confirmReader` 保持包级变量可注入 |
| `cli/cmd/port.go`                   | `portDeleteCmd.RunE` 在解析出 `tunnelID` + `portNumber` 后、`newSDKClient()` 前确认，提示含实际隧道 ID 与端口号；`init()` 注册 `--yes/-y`                                                      |
| `cli/cmd/auth.go`                   | `newSDKClient` 改为包级变量（测试可注入）                                                                                                                                                      |
| `cli/internal/i18n/messages.go`     | `CommonMessages` 新增 `FlagYes`/`ConfirmNonInteractive`/`DeleteAborted`；`PortMessages` 新增 `ConfirmDeletePort`                                                                               |
| `cli/internal/i18n/translations.go` | 上述 key 的中英文文案                                                                                                                                                                          |
| `cli/cmd/port_delete_test.go`       | 回归用例（见下表）                                                                                                                                                                             |

## 回归用例矩阵

| 用例               | 断言                                                   |
| ------------------ | ------------------------------------------------------ |
| 交互式 `n`         | 返回中止错误，DELETE 调用 0 次，提示含隧道 ID 与端口号 |
| 交互式空行         | 中止，DELETE 0 次                                      |
| 交互式 EOF         | 中止，DELETE 0 次                                      |
| 交互式 `y` / `yes` | 删除成功，DELETE 1 次且隧道 ID 正确，打印成功提示      |
| 非 TTY 无 `--yes`  | 返回错误且含 `--yes` 提示，DELETE 0 次                 |
| `--yes` / `-y`     | 跳过确认并删除；`--yes` 注册短选项 `y`                 |
| 删除失败（403）    | 返回错误，不打印成功提示                               |

## 验证

```bash
cd cli
go build ./...
go vet ./...
go test ./...
gofmt -l cmd/ internal/i18n/   # 新增/修改文件无输出
```

## 范围外

- `tunnel delete`（#80 / PR #81）与 `delete-all`（#45 / PR #52）的确认改造。
- `port create` / `port update` 的确认（非删除操作）。
- 服务端 API / Go SDK 变更；删除后的回收站或恢复能力（当前无此能力）。
