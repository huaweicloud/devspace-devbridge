---
title: 登录与凭证
description: 使用交互登录或 API Key 登录 DevBridge。
---

# 登录与凭证

<p class="lead">在创建、托管或连接隧道前，先使用 DevBridge CLI 建立登录状态。</p>

## 交互登录

个人开发环境优先使用交互登录：

```bash
devbridge auth login
```

CLI 会打开浏览器引导你完成身份认证，并将登录凭证保存到本地受保护的凭证存储中。写入时优先使用
系统密钥环（keyring，短暂失败会重试几次）；密钥环不可用或重试后仍失败时，降级保存到
`~/.huawei/devbridge/credentials`，权限严格设为 `0600`，并打印一次包含文件路径的警告。该降级文件
**未加密**，请妥善保管。

读取时优先使用系统密钥环中的有效凭据；若密钥环中不存在（正常未登录）或返回系统错误，CLI 会回退
读取本地凭据文件，并兼容旧版本写入 `config.yaml` 的凭据。通过系统密钥环成功写入后，会清理本地
降级副本；`devbridge auth logout` 会同时清除密钥环中的凭据和本地凭据文件。

## 使用 API Key

固定服务账号或自动化任务可以使用 API Key 直接登录：

建议通过环境变量或 stdin 注入，避免把密钥写进命令行：

```bash
# 环境变量（例如由密钥管理工具注入）
export HW_API_KEY="your-api-key"
devbridge auth login

# 或通过 stdin 管道
printf '%s' "$HW_API_KEY" | devbridge auth login
```

`auth login` 按 `--api-key`、`HW_API_KEY`、非终端 stdin 的顺序取第一个可用的密钥。
`--api-key` 仍然保留以兼容旧脚本，但密钥会出现在命令行历史和进程参数（`ps` /
`/proc/<pid>/cmdline`）中。不要把真实 API Key 直接写进命令、脚本或流水线定义。应通过受保护的
环境变量或密钥服务注入。

### 获取 API Key

你可以在 DevBridge 管理页面创建和管理 API Key：

> **API Key 管理页面**：<https://devstation.connect.huaweicloud.com/space/devbridge?tab=apikey>

在该页面创建新的 API Key 后，将其复制并通过环境变量 `HW_API_KEY` 注入 CLI 即可使用。

## 无浏览器与容器环境

容器、SSH 会话、CI Runner 等没有桌面或浏览器的环境，请使用 API Key 而非交互登录。

在 Linux 上，若 `DISPLAY` 与 `WAYLAND_DISPLAY` 均未设置，`devbridge auth login` 会检测到没有图形会话，跳过打开浏览器并立即退出，同时输出包含 API Key 管理页面链接与 `HW_API_KEY` / stdin 用法的提示。若存在图形会话但无法打开浏览器，或登录回调超时，CLI 同样会输出 API Key 引导信息。

没有 D-Bus 会话总线时，CLI 会跳过系统密钥环（避免自动拉起会话总线），改用本地凭据文件
`~/.huawei/devbridge/credentials`。如需在此类主机使用系统密钥环，可用
`dbus-run-session -- <command>` 包裹命令。

自动化或沙箱环境中建议这样使用：

```bash
export HW_API_KEY="your-api-key"
devbridge auth login

# 如果连 shell 历史也不想留，可用 stdin 管道：
printf '%s' "$HW_API_KEY" | devbridge auth login
```

可以提前在 [API Key 管理页面](https://devstation.connect.huaweicloud.com/space/devbridge?tab=apikey) 创建 API Key，在 CI 中通过受保护的环境变量注入，从而无需交互登录。

## 查看登录状态

```bash
devbridge auth status
```

状态命令用于确认当前身份和凭证是否有效，不应输出完整 API Key。

## 退出登录

```bash
devbridge auth logout
```

退出会清除 CLI 保存的登录凭证，但不会删除已创建的隧道。

不要通过直接删除配置目录代替正常退出，除非 CLI 已无法运行且你确认不需要保留本地状态。

## 凭证使用原则

- 个人终端使用交互登录；
- 自动化任务使用 API Key，通过环境变量注入；
- 不通过聊天、日志或工单传递 API Key；
- 不提交 `~/.huawei/devbridge`；
- 怀疑凭证泄露时立即退出、撤销并重新签发；
- Host 和 Connect 令牌只用于对应隧道和对应连接方向。

## 下一步

- [创建和管理隧道](./tunnels.md)
- [托管本地服务](./host.md)
