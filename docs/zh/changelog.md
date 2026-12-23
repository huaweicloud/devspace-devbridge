---
title: 更新日志
description: DevBridge 命令行工具与服务的变更日志。
---

# 更新日志

## 2026-12-23（1.0.0-release）

### 新增

- `delete`、`delete-all` 与 `port delete` 增加删除前确认：交互式终端默认拒绝即中止，仅输入 `y`/`yes` 放行；`--yes` / `-y` 跳过确认；非交互环境（脚本/CI）未提供 `--yes` 时安全失败，不执行删除（issue #45、#80、#84）。
- `devbridge show` 新增 **Host 在线状态** 字段，用于判断隧道当前是否有 Host 连接（issue #50）。

### 变更

- `ping` 单次探测失败后不再退出，按 `--interval` 持续探测直到 SIGINT/SIGTERM（对齐 `devtunnel ping` 语义）；退出码对齐 ICMP ping：全部探测成功退出码 0，存在失败探测（隧道断开/网关错误/请求未到达隧道服务）退出码 1。不再提供一次性探测模式，脚本与 CI 应依据持续命令的退出码判定（可配合 `timeout` 限时）（issue #86）。
- 技能脚本 `db_ping` 用 `timeout ${DB_PING_SECONDS:-3}` 包裹持续探测并按退出码判定连通性；`DB_PING_SECONDS=0` 时直通持续观测。

### 改进

- Host 端口热加载：运行中的 Host 按需刷新端口集合（约 1s 生效），`port create` / `port update` / `port delete` 后无需重启 Host；静态端口模式（`host -p` 指定端口）仍需重启，CLI 会输出明确提示与可复制的重启命令（issue #50）。
- 登录环节识别无浏览器环境（headless/容器），引导改用 `--api-key` 登录；登录超时改用专用引导文案，不再误称「无可用浏览器」（issue #83）。
- 收口限流语义：统一文档中 429/限流描述，优化 CLI 标签与 SDK WebSocket 4001 退避提示（issue #48）。
- HTTP 40400（版本过低）错误信息附带可操作的一键升级指引（issue #42）。

### 修复

- 修复 `connect` 会话因残留 `defer` 被立即关闭的问题。
- 修复 `install.ps1 -Help` 打印帮助后继续执行安装流程的问题（issue #51）。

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
