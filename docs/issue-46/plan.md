# Plan: Issue #46

> 基线：`develop`（`feat/issue-46` 基于 `origin/develop`）。分支 `feat/issue-46`，PR base = `develop`。

## 决策

| 决策点 | 选择 | 理由 |
|--------|------|------|
| eval 消除方式 | bash 数组直接调用 `"${argv[@]}"` | 只做输入过滤可绕过；数组不经过 shell 二次解析，`;`、`$()`、反引号都只是普通字符 |
| 重试/纠错逻辑 | 在数组副本上替换/移除元素 | 保持原有「缺 flag / 未知 flag / 未知子命令」自愈能力，且不再拼字符串 |
| tunnel ID 校验 | `^[a-z2-7]{8}$`（8 位小写 Base32） | 与 `docs/guide/overview.md` 定义一致，纵深防御 |
| 进程停止 | systemd `systemctl stop` / PID 文件 | 共享 ECS 上 `pkill -f` 无法区分归属 |
| 隧道 ID 解析 | 脚本内固定 `DEVBRIDGE_LANG=en` + 中英双语匹配 + 格式校验 | `--json` 属 Issue #26 范围，短期固定 en 即可稳定 |
| API Key 传递 | `HW_API_KEY` 环境变量为主，stdin 为辅，flag 优先级最高 | CLI 已有 `envHWAPIKey` 常量与 `loadFromEnv()`，改动最小；文件描述符不进入 argv |
| 旧 CLI 兼容 | `auth login --help` 探测 `HW_API_KEY`，不支持则回退 argv + 告警 | 避免旧版 CLI 在无浏览器环境下卡住浏览器登录 |

## 实施顺序（原子提交）

1. `docs(issue-46)`: spec / plan / task 文档。
2. `feat(cli): #46 auth login 支持 HW_API_KEY 环境变量与 stdin 管道`
   - `internal/auth/loginkey.go`（新增）：`ResolveLoginAPIKey` / `EnvAPIKey` / `IsTerminal`
   - `internal/auth/loginkey_test.go`（新增）：优先级、去空白、终端判定、读取错误
   - `cmd/auth.go`：login 走密钥解析；`--api-key` help 文案标注 env/stdin
   - `internal/i18n`：新增 `Msg.Auth.LoginAPIKeyFlag` 双语文案
3. `fix(scripts): #46 devbridge_cmd.sh 数组化调用，移除 eval 注入面`
   - `_db_exec_retry` 改数组签名与数组纠错；`db_*` 全部数组调用；tunnel ID 校验；`db_host_bg` 位置参数；API Key 走环境变量
   - 新增 `scripts/tests/devbridge_cmd_test.sh`（mock CLI 回归注入与参数保真）
4. `fix(setup): #46 setup 脚本精准停止进程、语言无关解析、API Key 去 argv`
   - `setup-devbridge-ssh.sh` + `setup-devbridge-ssh-windows.txt`
5. `docs(issue-46): #46 说明 API Key 加密边界与安全传入方式`（`setup/一键安装预启动指导.md`）

## 验证策略

- Go：`go build ./...` + `go test ./...`（新增 auth 用例）。
- Shell：`bash -n` 语法检查；`scripts/tests/devbridge_cmd_test.sh` 通过；`grep` 断言 `devbridge_cmd.sh` 无 `eval "$cmd"`、setup 无 `pkill -f "devbridge host"`。
- 手工核对：`DEVBRIDGE_LANG=zh` 下解析函数仍返回 ID；Windows 脚本仅按 PID/计划任务停止。