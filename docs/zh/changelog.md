---
title: 更新日志
description: DevBridge 命令行工具与服务的变更日志。
---

# 更新日志

## 2026-12-30

### 新增

- `delete`、`delete-all` 与 `port delete` 增加删除前确认：交互式终端默认拒绝即中止，仅输入 `y`/`yes` 放行；可用 `--yes` / `-y` 跳过确认；非交互环境中未提供 `--yes` 时直接失败，不执行删除（issue #45、#80、#84）。
- `devbridge show` 新增 **Host 在线状态** 字段，可判断隧道当前是否有 Host 连接（issue #50）。

### 变更

- `ping` 行为对齐 `devtunnel ping`：默认持续探测直到 `Ctrl+C` 中断，全部成功时退出码为 0；业务服务返回的 4xx/5xx 不视为连接失败，继续探测；出现网络层错误时立即退出并返回退出码 1。不再提供一次性探测模式，脚本与 CI 可依据退出码判定连通性（issue #86）。
- 技能脚本 `db_ping` 适配新的 `ping` 行为，按退出码判断连通性；设置 `DB_PING_SECONDS=0` 可保持持续观测。
- 浏览器登录跳转与 API Key 管理页面地址改为 `https://developer.huaweicloud.com/devbridge/redirect` 和 `https://developer.huaweicloud.com/devbridge?tab=apikey`。
- 密钥环读取回退的诊断日志改为 debug 级别，仅在 `-v` / `--verbose` 时输出；没有系统密钥环的环境正常登录不再打印警告。

### 改进

- 运行中的 Host 可自动感知端口变更：`port create` / `port update` / `port delete` 后无需重启 Host，通常约 1 秒内生效；以 `host -p` 指定静态端口时仍需重启，CLI 会给出明确提示与重启命令（issue #50）。
- 登录流程支持无浏览器环境（headless/容器），会引导改用 `--api-key` 登录；登录超时也不再误报「无可用浏览器」（issue #83）。
- 统一限流相关文档与错误提示，SDK 连接被限流时给出更明确的退避提示（issue #48）。
- 当 CLI 版本过低（错误码 40400）时，错误信息中附带一键升级指引（issue #42）。
- `host <隧道ID> -p` 现在会先同步隧道的端口配置（缺少的创建、多余的删除），再以静态端口模式托管，避免端口与隧道配置不一致。
- `connect` 现在能识别 Host 离线，以及网关重启期间的 `tunnel not found`：在确认隧道仍存在后进行有界自动重连，并恢复本地端口映射；Go SDK 新增 `ErrHostOffline` 错误。
- `auth login` 的 API Key 校验切换到独立的 NS 域名。

### 修复

- `auth login` 现在支持从 `HW_API_KEY` 环境变量或非终端 stdin 读取 API Key（优先级：`--api-key` > 环境变量 > stdin），脚本无需再把密钥放进进程参数；登录引导及 setup/skill 脚本改为优先使用环境变量或 stdin。
- 凭据存储现在会重试短暂的 Keyring 写入失败，仍失败时降级到仅本用户可读（`0600`）的本地凭据文件并给出一次性警告；Keyring 写入成功后清理旧降级副本，退出登录时同时清除 Keyring 与本地文件。
- 修复 `connect` 建立连接后可能立即断开的问题。
- 修复 `install.ps1 -Help` 打印帮助后仍继续执行安装流程的问题（issue #51）。
- 修复 Go SDK：Host 首次连接后遇到 duplicate host 会被误判为致命错误、中止重连的问题。
- 修复 Windows 终端检测：改用 `term/isatty`，修复确认提示与管道 stdin 的交互，并修正系统语言（LANGID）判断。
- 修复 CLI：删除前确认提示改为输出到 stderr，不再污染命令的标准输出。
- Linux 密钥环探测现在会先认证 D-Bus session 连接，并在发起请求前确认 `org.freedesktop.secrets` 已拥有或可激活；存在 session bus 但没有 Secret Service 的环境会回退到本地凭据文件，`auth logout` 可正常成功，不再崩溃。

## 2026-11-23

### 新增

- Go SDK（v0.1.0-release）：
  - 隧道管理：创建、查询、更新、删除
  - 端口管理：创建、查询、更新、删除
  - 令牌签发：Host / Connect 令牌
  - Host 托管：通过 WebSocket + SSH 隧道转发本地端口，支持 `OnReady` 就绪回调与断线自动重连
  - Connect 连接：连接远端隧道并建立本地端口映射，支持 `OnReady` 就绪回调与断线自动重连
  - 客户端配置：API Key、自定义网关地址、自定义 HTTP 客户端、WebSocket 握手请求头、状态输出控制
  - 错误处理：提供 `ErrMissingAPIKey`、`ErrTunnelNotFound`、`ErrDuplicateHost`、`ErrQuotaExceeded` 等 sentinel error，支持 `IsAPIError` 提取业务错误码
  - 国际化支持：通过 `DEVBRIDGE_LANG` 环境变量切换语言

## 2026-11-06

### 改进

- 端侧上报版本号，版本过低时提示升级，并附一键升级命令。
- `ping` 区分「网络不通」与「业务返回错误」：业务返回 4xx/5xx 时视为网络正常，继续探测。

### 修复

- 修复网络异常时可能出现的重连风暴。
- 修复 `ping` 长时间运行时的资源泄漏。
- 修复 `--allow-anonymous` / `--deny-anonymous` 参数解析错误。
- 安装包增加安装前校验。

### 移除

- 移除客户端本地版本自检。
- 移除 `config get/set/unset` 命令。

## 2026-09-21

### 改进

- 新增 `config` 命令，用于查看与自定义网关连接配置。
- 默认网关地址与 SNI 域名切换至 `devbridge-s2.hwtunnel.com`。
- 支持全端口托管（端口 `-1`），需使用 DevBox 场景的 API Key。
- 同一隧道同一时间仅允许一个 Host 连接，并对重复连接返回更明确的错误提示。

## 2026-08-31

### 改进

- 认证方式由 AK/SK 迁移至 API Key，并新增 `--api-key` 参数与 `HW_API_KEY` 环境变量。
- 登录凭证优先存储于操作系统钥匙串（Keyring）。
- `host` 与 `connect` 支持 API Key 鉴权与默认隧道。
- `connect --token` 模式要求显式指定隧道 ID。
- `devbridge show` 新增 Host/Connect 连接数与上传、下载流量统计。
- 新增 API Key 管理页面，支持在线创建、查看与删除 API Key，并按 DevBridge、DevBox 使用场景区分。

### 移除

- 移除 AK/SK 登录相关参数（`--access-key`、`--secret-key`、`--security-token`）。
- 移除 `list` 与 `port list` 命令的 JSON 输出参数。
- 移除 `--huaweicloud` 与 `loginType` 参数。

## 2026-08-11

### 改进

- 新增 `limits` 命令，用于查看账户配额与当前使用情况。
- 新增 `echo` 与 `ping` 调试工具，用于验证隧道链路。
- 全局新增 `-v` / `--verbose` 参数，用于启用调试级别日志。

## 2026-07-31

### 改进

- 支持通过 Bash 与 PowerShell 安装，覆盖 x86-64 与 ARM64 架构。
- 支持交互登录、AK/SK 登录与临时凭证登录，并提供登录状态查询与退出。
- 隧道支持创建、列表、查看、更新、删除、令牌签发以及默认隧道管理。
- 端口支持增删改查、协议选择与匿名访问控制。
- Host 支持托管多个本地端口、创建临时隧道以及断线自动重连。
- Connect 支持本地端口映射与断线自动重连。
- 提供隧道与端口的 REST API 及相应错误码。
