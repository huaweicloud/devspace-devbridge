# Spec: Issue #46 — devbridge_cmd.sh eval 注入与 setup 脚本误杀/本地化解析/API Key 暴露

> 类型：安全缺陷修复（type/bug + area/security） | 复杂度：中等 | 来源：Issue #46（PR #44 检视发现）
> 上游 Issue Agent 已发布 spec（Issue 评论 📋 Spec Document），本文档为 coding 侧落地的执行版，范围与之一致。

## Objective

修复 4 项脚本层安全缺陷：

1. `skills/huawei-cloud-devbridge-tunnel/scripts/devbridge_cmd.sh` 使用 `eval` 拼接参数执行 CLI → shell 命令注入。
2. `setup/setup-devbridge-ssh.sh` Step 7 用 `pkill -f "devbridge host"` 清场 → 误杀同机其他用户/其他隧道的 host 进程。
3. setup 通过解析英文 `Tunnel ID` 文本获取隧道 ID → `DEVBRIDGE_LANG=zh` 或文案变化时 setup 直接退出。
4. API Key 经 `--api-key` 传入 CLI → 暴露在进程 argv（`ps` / `/proc/<pid>/cmdline`）；`/etc/machine-id` 派生密钥的加密边界未文档化。

**成功标准**：Issue 验收标准 6 条全部满足（见下）。

## Scope

### In Scope

1. `devbridge_cmd.sh`：删除全部 `eval "$cmd"`；`_db_exec_retry` 改为 bash 数组传参，重试/纠错逻辑在数组上操作（替换/移除元素、追加重试 flag）；所有 `db_*` 入口直接 `"${argv[@]}"` 调用；tunnel ID 入口处做 `^[a-z2-7]{8}$` 纵深校验；`db_host_bg` 的 `bash -c` 改为位置参数传递；API Key 登录改环境变量。
2. `setup/setup-devbridge-ssh.sh`：Step 7 删除 `pkill -f`（systemd 用 `systemctl stop`，无 systemd 用 PID 文件只杀自身进程）；脚本全程 `export DEVBRIDGE_LANG=en`；隧道 ID 提取语言无关 + 格式校验 + 失败时打印原始输出；登录改 `HW_API_KEY=... devbridge auth login`（旧 CLI 不支持时回退 argv 并告警）；wrapper 同步；加密边界说明。
3. `setup/setup-devbridge-ssh-windows.txt`：登录改 `$env:HW_API_KEY`；`$env:DEVBRIDGE_LANG="en"`；隧道 ID 解析语言无关 + 校验；Step 7 只停止计划任务与自身记录的 PID，不再 `Stop-Process` 全部 devbridge 进程。
4. `cli/cmd/auth.go` + `cli/internal/auth/`：`auth login` 密钥来源优先级 = `--api-key` flag > `HW_API_KEY` 环境变量 > 非终端 stdin 管道。
5. 文档：`setup/一键安装预启动指导.md` 说明加密边界（machine-id/UUID 派生仅防误读，不防同机其他用户/root）与 API Key 的安全传入方式。
6. 测试：新增 `devbridge_cmd.sh` 注入/参数保真回归测试脚本；新增 CLI `auth` 密钥解析单元测试。

### Out of Scope

- `devbridge` 查询命令的 `--json` 结构化输出（归 Issue #26）。
- keyring/root-only secret 的长期方案完整落地（本 Issue 仅做 env/stdin 入口与文档边界）。
- CLI 既有命令行为/输出格式变更。

## Acceptance Criteria

- [ ] `devbridge_cmd.sh` 不再使用 `eval` 拼接参数；所有 CLI 调用使用数组/引号参数
- [ ] 注入用例回归：`db_show 'abc12345; touch /tmp/pwned'` 不执行附加命令
- [ ] `setup-devbridge-ssh.sh` 只停止自己启动的 host（systemd/PID），不再 `pkill` 全部
- [ ] setup 在 `DEVBRIDGE_LANG=zh` 下仍能正确取得 tunnel ID（脚本内固定 en）
- [ ] API Key 不出现在 argv；`auth login` 支持 `HW_API_KEY` env 与 stdin
- [ ] 文档说明加密边界
- [ ] 新增脚本注入/解析测试与 CLI 单元测试，现有测试通过

## Risks & Mitigations

| Risk | Impact | Mitigation |
|------|--------|------------|
| 数组化改造面广（纠错重试逻辑） | Med | 外部 `db_*` 签名不变；重试逻辑在数组副本上操作，失败路径保持原行为（回显 stderr + 原退出码） |
| 严格 tunnel ID 校验（`^[a-z2-7]{8}$`）可能拒绝历史格式 | Med | 仅用于单 ID 入口（show/delete/update/port create/port delete/host）；`port list` 无参数时保持原行为；格式与 `docs/guide/overview.md` 一致 |
| 旧版 CLI 不支持 env 登录 | Med | setup 先用 `auth login --help` 探测是否提及 `HW_API_KEY`，不支持则回退 `--api-key` 并告警提示升级 |
| Windows 计划任务需精确停止进程 | Low | 只停计划任务 + wrapper 写入的 PID 文件，删除全局 `Stop-Process` |