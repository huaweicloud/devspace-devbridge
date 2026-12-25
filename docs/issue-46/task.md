# Task Breakdown: Issue #46

| # | 任务 | 文件 | 完成判据 |
|---|------|------|----------|
| T1 | 需求/方案文档 | `docs/issue-46/spec.md`、`plan.md`、`task.md` | 与 Issue 验收项一一对应 |
| T2 | CLI 密钥来源解析 | `cli/internal/auth/loginkey.go`（新增）、`cmd/auth.go`、`internal/i18n/*` | flag > env > stdin；单测覆盖优先级与去空白 |
| T3 | CLI 单测 | `cli/internal/auth/loginkey_test.go`（新增） | `go test ./...` 通过 |
| T4 | `devbridge_cmd.sh` 去 eval、数组化 | `skills/.../scripts/devbridge_cmd.sh` | 无 `eval "$cmd"`；`db_*` 全部数组调用；tunnel ID 校验 |
| T5 | 注入回归测试 | `skills/.../scripts/tests/devbridge_cmd_test.sh`（新增） | 注入字符串不执行；含空格/分号的参数作为单参数到达 CLI |
| T6 | setup（Linux）进程/解析/密钥 | `setup/setup-devbridge-ssh.sh` | 无 `pkill -f "devbridge host"`；固定 en；`HW_API_KEY` 登录；PID 文件兜底 |
| T7 | setup（Windows）同步 | `setup/setup-devbridge-ssh-windows.txt` | `$env:HW_API_KEY`、`$env:DEVBRIDGE_LANG="en"`、只按 PID/计划任务停止 |
| T8 | 加密边界文档 | `setup/一键安装预启动指导.md` | 说明 machine-id/UUID 派生边界、env/stdin 用法、shell history 风险 |
| T9 | 自审查 + 验证 | — | `go build`/`go test`/`bash -n`/脚本测试全绿 |
| T10 | 建 PR + Issue 评论 + A2A QA | — | PR 关联 #46，A2A 交办 qa |

## 验收项 → 实现映射

| Issue 验收项 | 实现 |
|--------------|------|
| 不再使用 eval 拼接参数 | T4（`_db_exec_retry` 数组签名 + 全部调用点） |
| `db_show '...; touch ...'` 不执行 | T4（数组调用）+ T5（回归用例） |
| 只停止自己启动的 host | T6（Step 7）、T7（Step 7） |
| `DEVBRIDGE_LANG=zh` 仍能取 tunnel ID | T6（`export DEVBRIDGE_LANG=en` + 双语匹配 + 校验） |
| API Key 不出现在 argv | T2（env/stdin）+ T6/T7（env 登录）+ T4（`_db_ensure_auth`） |
| 文档说明加密边界 | T8 |
| shellcheck / 脚本测试（可选） | T5（注入 + 参数保真） |