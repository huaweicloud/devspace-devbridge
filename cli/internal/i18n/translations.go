/*
 * Copyright (c) Huawei Technologies Co., Ltd. 2026-2027. All rights reserved.
 */

package i18n

func init() {
	registerCommonMessages()
	registerAuthMessages()
	registerTunnelMessages()
	registerTunnelValidationMessages()
	registerPortMessages()
	registerLimitsMessages()
	registerEchoMessages()
	registerPingMessages()
	registerEchoDiagnosticsMessages()
	registerConfigMessages()
	registerConnectMessages()
}

// registerCommonMessages loads its message group into Msg.
func registerCommonMessages() {
	Msg.Common.VersionInfo = Message{ZH: "DevBridge 远程隧道端口转发工具", EN: "DevBridge remote tunnel port forwarding tool"}
	Msg.Common.Day = Message{ZH: "天", EN: "day"}
	Msg.Common.Days = Message{ZH: "天", EN: "days"}
	Msg.Common.Hour = Message{ZH: "小时", EN: "hour"}
	Msg.Common.Hours = Message{ZH: "小时", EN: "hours"}
	Msg.Common.Expired = Message{ZH: "已过期", EN: "expired"}
	Msg.Common.AuthCommands = Message{ZH: "认证命令", EN: "Authentication commands"}
	Msg.Common.FlagAPIKey = Message{ZH: "API Key", EN: "API Key"}
	Msg.Common.FlagVerbose = Message{ZH: "启用调试日志", EN: "Enable debug logging"}
	Msg.Common.FlagEchoPort = Message{
		ZH: "本地服务器端口号 (未指定则自动分配随机端口)",
		EN: "Local server port number (auto-assign random port if not specified)",
	}
	Msg.Common.FlagInterface = Message{ZH: "本地接口地址", EN: "Local interface address"}
	Msg.Common.FlagPingInterval = Message{ZH: "消息间隔(毫秒)", EN: "Interval between messages in ms"}
	Msg.Common.UpdateLabel = Message{ZH: "更新方式：", EN: "Update:"}
	Msg.Common.UpgradeRequiredHint = Message{
		ZH: "当前 CLI 版本过低，请升级后重试",
		EN: "your CLI version is too old, please upgrade and retry",
	}
	Msg.Common.FlagYes = Message{ZH: "跳过确认直接执行", EN: "Skip confirmation and execute directly"}
	Msg.Common.ConfirmNonInteractive = Message{ZH: "非交互环境无法确认，请加 --yes 参数后重试", EN: "cannot confirm in a non-interactive environment; re-run with --yes"}
	Msg.Common.DeleteAborted = Message{ZH: "已取消操作，未执行删除", EN: "Operation aborted, nothing was deleted"}
}

// registerAuthMessages loads its message group into Msg.
func registerAuthMessages() {
	Msg.Auth.LoginSuccess = Message{ZH: "登录成功", EN: "Login successful"}
	Msg.Auth.LogoutSuccess = Message{ZH: "注销成功", EN: "Logout successful"}
	Msg.Auth.LogoutShort = Message{ZH: "注销并清除凭证", EN: "Logout and clear credentials"}
	Msg.Auth.NotLoggedIn = Message{ZH: "未登录", EN: "Not logged in"}
	Msg.Auth.StatusShort = Message{ZH: "显示登录状态", EN: "Show login status"}
	Msg.Auth.UserName = Message{ZH: "用户名", EN: "User Name"}
	Msg.Auth.OpenBrowser = Message{ZH: "正在打开浏览器...", EN: "Opening browser..."}
	Msg.Auth.BrowserOpened = Message{ZH: "浏览器已打开，请在浏览器中完成登录", EN: "Browser opened, please complete login in browser"}
	Msg.Auth.NoBrowserHint = Message{
		ZH: "无可用浏览器，请改用 API Key 登录。API Key 管理页面: %s\n" +
			"设置 HW_API_KEY 环境变量后运行 devbridge auth login，或通过 stdin 管道传入密钥。",
		EN: "No browser available, please log in with an API key instead. API key management page: %s\n" +
			"Set the HW_API_KEY environment variable then run devbridge auth login, or pipe the key on stdin.",
	}
	Msg.Auth.LoginWaitHint = Message{
		ZH: "已打开浏览器，正在等待登录回调（按 Ctrl+C 取消）。如无浏览器或无法打开，" +
			"请使用 API Key 登录：设置 HW_API_KEY 环境变量后运行 devbridge auth login，或通过 stdin 管道传入密钥。" +
			"API Key 管理页面: %s",
		EN: "Browser opened, waiting for login callback (press Ctrl+C to cancel). If no browser is " +
			"available or it cannot be opened, log in with an API key: " +
			"set HW_API_KEY and run devbridge auth login, or pipe the key on stdin. " +
			"API Key management page: %s",
	}
	Msg.Auth.LoginTimeoutHint = Message{
		ZH: "登录超时。请重试，或改用 API Key 登录：\n" +
			"    设置 HW_API_KEY 环境变量后运行 devbridge auth login，或通过 stdin 管道传入密钥。\n" +
			"    API Key 管理页面: %s",
		EN: "Login timed out. Please retry, or log in with an API key instead:\n" +
			"    set HW_API_KEY and run devbridge auth login, or pipe the key on stdin.\n" +
			"    API Key management page: %s",
	}
	Msg.Auth.LoginShort = Message{ZH: "登录华为云", EN: "Login to Huawei Cloud"}
	Msg.Auth.LoginErrorHint = Message{
		ZH: "请前往管理页面删除 API Key 后重试。API Key 管理页面: %s",
		EN: "Please go to the management page to delete API Keys and try again. API Key management page: %s",
	}
	Msg.Auth.LoggedInHuaweiCloud = Message{ZH: "已登录 (华为云 IAM)", EN: "Logged in (Huawei Cloud IAM)"}
	Msg.Auth.LoginFailed = Message{ZH: "登录失败", EN: "login failed"}
	Msg.Auth.APIKeyInvalid = Message{ZH: "API Key 无效或已禁用", EN: "api key is invalid or disabled"}
	Msg.Auth.MissingAPIKey = Message{ZH: "缺少 API Key", EN: "missing api key"}
	Msg.Auth.LoginAPIKeyFlag = Message{
		ZH: "API Key（也可通过 HW_API_KEY 环境变量或 stdin 管道提供，避免留在命令行历史与进程参数中）",
		EN: "API key (can also be supplied via the HW_API_KEY environment variable or stdin, keeping it out of shell history and process arguments)",
	}
	Msg.Auth.APIKeyTooLong = Message{ZH: "stdin 中的 API Key 过长", EN: "API key from stdin is too long"}
	Msg.Auth.LoginTimeout = Message{ZH: "登录超时", EN: "login timeout"}
	Msg.Auth.ErrorCodeMsg = Message{ZH: "错误码: %s, 错误信息: %s", EN: "error code: %s, error message: %s"}
	Msg.Auth.NoCredential = Message{
		ZH: "未找到凭证，请先登录（devbridge auth login）",
		EN: "no credential found, please login first (devbridge auth login)",
	}
	Msg.Auth.VerifyRequestFailed = Message{ZH: "构建验证请求失败", EN: "build verify request"}
	Msg.Auth.VerifyAPIKeyFailed = Message{ZH: "验证 API Key 失败", EN: "verify api key"}
	Msg.Auth.VerifyResponseRead = Message{ZH: "读取验证响应失败", EN: "read verify response"}
	Msg.Auth.VerifyUnexpected = Message{
		ZH: "验证 API Key 失败: 异常状态码 %d, 响应体=%s",
		EN: "verify api key: unexpected status %d, body=%s",
	}
	Msg.Auth.LoadConfigFailed = Message{ZH: "加载配置失败", EN: "load config"}
	Msg.Auth.KeyringFallbackWarning = Message{
		ZH: "警告：系统密钥环不可用，已降级保存到本地文件（%s）。该文件未加密，请妥善保管。",
		EN: "Warning: system keyring unavailable, falling back to local file (%s). Credentials in this file are not encrypted; keep it private.",
	}

}

// registerTunnelMessages loads its message group into Msg.
func registerTunnelMessages() {
	Msg.Tunnel.TunnelID = Message{ZH: "隧道ID", EN: "Tunnel ID"}
	Msg.Tunnel.TunnelExpiration = Message{ZH: "隧道过期时间", EN: "Tunnel Expiration"}
	Msg.Tunnel.PortCount = Message{ZH: "端口数", EN: "Port Count"}
	Msg.Tunnel.TunnelUpdated = Message{ZH: "隧道更新成功", EN: "Tunnel updated successfully"}
	Msg.Tunnel.TunnelDeleted = Message{ZH: "隧道删除成功", EN: "Tunnel deleted successfully"}
	Msg.Tunnel.TunnelDeletedAll = Message{ZH: "所有隧道已删除", EN: "All tunnels deleted"}
	Msg.Tunnel.TunnelNotFound = Message{ZH: "隧道不存在", EN: "Tunnel not found"}
	Msg.Tunnel.TunnelDescInvalid = Message{
		ZH: "隧道描述无效: 仅中文、字母、数字，长度0-64",
		EN: "Invalid tunnel description: only Chinese characters, digits, letters, length 0-64",
	}
	Msg.Tunnel.TunnelNameInvalid = Message{
		ZH: "隧道名称无效: 仅中文、字母、数字、连字符（不可开头/结尾），长度1-64",
		EN: "Invalid tunnel name: only Chinese characters, letters, digits, hyphens (not at start/end), length 1-64",
	}
	Msg.Tunnel.TunnelListEmpty = Message{ZH: "没有隧道", EN: "No tunnels found."}
	Msg.Tunnel.ListShort = Message{ZH: "列出所有隧道", EN: "List all tunnels"}
	Msg.Tunnel.CreateShort = Message{ZH: "创建新隧道", EN: "Create a new tunnel"}
	Msg.Tunnel.ShowShort = Message{ZH: "显示隧道详情", EN: "Show tunnel details"}
	Msg.Tunnel.UpdateShort = Message{ZH: "更新隧道设置", EN: "Update tunnel settings"}
	Msg.Tunnel.DeleteShort = Message{ZH: "删除隧道", EN: "Delete a tunnel"}
	Msg.Tunnel.DeleteAllShort = Message{ZH: "删除所有隧道", EN: "Delete all tunnels"}
	Msg.Tunnel.SetShort = Message{ZH: "设置默认隧道", EN: "Set default tunnel"}
	Msg.Tunnel.UnsetShort = Message{ZH: "取消默认隧道", EN: "Unset default tunnel"}
	Msg.Tunnel.DefaultTunnelSet = Message{ZH: "默认隧道已设置为", EN: "Default tunnel set to"}
	Msg.Tunnel.DefaultTunnelUnset = Message{ZH: "默认隧道已清除", EN: "Default tunnel unset"}
	Msg.Tunnel.DefaultTunnelCleared = Message{ZH: "默认隧道已随隧道删除而清除", EN: "Default tunnel cleared as the tunnel was deleted"}
	Msg.Tunnel.TokenIssueShort = Message{ZH: "颁发隧道访问令牌", EN: "Issue tunnel access token"}
	Msg.Tunnel.Scope = Message{ZH: "范围", EN: "Scope"}
	Msg.Tunnel.Token = Message{ZH: "令牌", EN: "Token"}
	Msg.Tunnel.HostConnectionCount = Message{ZH: "Host 连接数", EN: "Host Connection Count"}
	Msg.Tunnel.HostOnlineStatus = Message{ZH: "Host 在线状态", EN: "Host Online Status"}
	Msg.Tunnel.StatusOnline = Message{ZH: "在线", EN: "online"}
	Msg.Tunnel.StatusOffline = Message{ZH: "离线", EN: "offline"}
	Msg.Tunnel.ClientConnectionCount = Message{ZH: "Client 连接数", EN: "Client Connection Count"}
	Msg.Tunnel.TotalUploadBytes = Message{ZH: "总上传字节", EN: "Total Upload Bytes"}
	Msg.Tunnel.TotalDownloadBytes = Message{ZH: "总下载字节", EN: "Total Download Bytes"}
	Msg.Tunnel.Name = Message{ZH: "名称", EN: "Name"}
	Msg.Tunnel.Description = Message{ZH: "描述", EN: "Description"}
	Msg.Tunnel.CreateFailed = Message{ZH: "创建隧道失败", EN: "Failed to create tunnel"}
	Msg.Tunnel.UpdateFailed = Message{ZH: "更新隧道失败", EN: "Failed to update tunnel"}
	Msg.Tunnel.FlagDescription = Message{ZH: "隧道描述", EN: "Tunnel description"}
	Msg.Tunnel.FlagExpiration = Message{ZH: "过期时间(小时, 1-720)", EN: "Expiration hours (1-720)"}
	Msg.Tunnel.FlagName = Message{ZH: "隧道名称", EN: "Tunnel name"}
	Msg.Tunnel.FlagScope = Message{
		ZH: "令牌范围, 选项: host, connect (必填)",
		EN: "Token scope, options: host, connect (required)",
	}
}

// registerTunnelValidationMessages loads its message group into Msg.
func registerTunnelValidationMessages() {
	Msg.Tunnel.ConfirmDelete = Message{
		ZH: "将删除隧道 %s，此操作不可恢复。确认删除？[y/N] ",
		EN: "This will delete tunnel %s and cannot be undone. Continue? [y/N] ",
	}
	Msg.Tunnel.ConfirmDeleteAll = Message{
		ZH: "将删除账号下所有隧道，此操作不可恢复。确认删除？[y/N] ",
		EN: "This will delete ALL tunnels under your account and cannot be undone. Continue? [y/N] ",
	}
}

// registerPortMessages loads its message group into Msg.
func registerPortMessages() {
	Msg.Port.Protocol = Message{ZH: "协议", EN: "Protocol"}
	Msg.Port.AllowAnonymous = Message{ZH: "允许匿名", EN: "Allow Anonymous"}
	Msg.Port.PortCreated = Message{ZH: "端口创建成功", EN: "Port created successfully"}
	Msg.Port.PortUpdated = Message{ZH: "端口更新成功", EN: "Port updated successfully"}
	Msg.Port.PortListEmpty = Message{ZH: "该隧道没有绑定端口", EN: "No ports bound to this tunnel."}
	Msg.Port.Port = Message{ZH: "端口", EN: "Port"}
	Msg.Port.TunnelID = Message{ZH: "隧道ID", EN: "Tunnel ID"}
	Msg.Port.PortCreateShort = Message{ZH: "为持久隧道添加本地端口", EN: "Add a local port to a persistent tunnel"}
	Msg.Port.PortListShort = Message{ZH: "列出隧道端口", EN: "List ports of a tunnel"}
	Msg.Port.PortShowShort = Message{ZH: "显示端口详情", EN: "Show port details"}
	Msg.Port.PortUpdateShort = Message{ZH: "更新端口设置", EN: "Update port settings"}
	Msg.Port.PortDeleteShort = Message{ZH: "从隧道删除端口", EN: "Delete a port from tunnel"}
	Msg.Port.PortShort = Message{ZH: "管理隧道端口", EN: "Manage tunnel ports"}
	Msg.Port.FlagPortNumber = Message{ZH: "端口号", EN: "Port number"}
	Msg.Port.FlagPortRequired = Message{ZH: "端口号 (必填)", EN: "Port number (required)"}
	Msg.Port.FlagProtocol = Message{ZH: "端口协议 (选项: http/https/auto)", EN: "Port protocol (options: http/https/auto)"}
	Msg.Port.FlagAllowAnon = Message{ZH: "允许匿名客户端访问", EN: "Allow anonymous client access"}
	Msg.Port.FlagDenyAnon = Message{ZH: "禁止匿名客户端访问", EN: "Deny anonymous client access"}
	Msg.Port.FlagAllowAnonConflict = Message{
		ZH: "不能同时使用 --allow-anonymous 和 --deny-anonymous",
		EN: "cannot combine --allow-anonymous and --deny-anonymous",
	}
	Msg.Port.DeleteSuccess = Message{ZH: "端口 %d 已从隧道 %s 删除。\n", EN: "Port %d removed from tunnel %s.\n"}
	Msg.Port.InvalidProtocol = Message{
		ZH: "协议必须是 http、https、auto 之一，当前为: %s",
		EN: "protocol must be one of http, https, auto, got: %s",
	}
	Msg.Port.AddFailed = Message{ZH: "添加端口 %d 失败: %w", EN: "failed to add port %d: %w"}
	Msg.Port.PortChangeHint = Message{ZH: "提示: 动态端口模式的 Host 约 1 秒内自动同步端口变更；若 Host 以 -p/--ports 显式指定端口启动，需重启生效: devbridge host %s -p <端口列表>", EN: "Hint: a Host in dynamic port mode syncs this change within about 1s; a Host started with explicit -p/--ports must be restarted to apply it: devbridge host %s -p <ports>"}
	Msg.Port.DeleteFailed = Message{ZH: "删除端口 %d 失败: %w", EN: "failed to delete port %d: %w"}
	Msg.Port.ConfirmDeletePort = Message{ZH: "删除端口 %d（隧道 %s）？此操作不可恢复，确认删除？[y/N] ", EN: "Delete port %d from tunnel %s? This action cannot be undone. Continue? [y/N] "}
}

// registerLimitsMessages loads its message group into Msg.
func registerLimitsMessages() {
	Msg.Limits.LimitsShort = Message{ZH: "查看限制和余额", EN: "View limits and balance"}
	Msg.Limits.ActiveTunnels = Message{ZH: "活跃隧道数", EN: "Active Tunnels"}
	Msg.Limits.MaxTunnels = Message{ZH: "隧道数上限", EN: "Max Tunnels"}
	Msg.Limits.MaxPortsPerTunnel = Message{ZH: "单隧道端口数上限", EN: "Max Ports Per Tunnel"}
	Msg.Limits.MaxHostsPerTunnel = Message{ZH: "单隧道 Host 数上限", EN: "Max Hosts Per Tunnel"}
	Msg.Limits.MaxHTTPRequestsPerMinutePerPort = Message{
		ZH: "单端口 HTTP 请求频率上限",
		EN: "Max HTTP Requests Per Minute Per Port",
	}
	Msg.Limits.MaxConnectionsPerPort = Message{ZH: "单隧道并发连接上限", EN: "Concurrent Connections per Tunnel"}
	Msg.Limits.QuotaResetAt = Message{ZH: "配额重置时间", EN: "Quota Reset At"}
	Msg.Limits.QuotaBytes = Message{ZH: "流量配额", EN: "Quota Bytes"}
	Msg.Limits.Current = Message{ZH: "当前用量", EN: "Current"}
	Msg.Limits.MaxTunnelBandwidth = Message{ZH: "隧道带宽上限", EN: "Max Tunnel Bandwidth"}

}

// registerEchoMessages loads its message group into Msg.
func registerEchoMessages() {
	Msg.Echo.EchoStarted = Message{ZH: "Echo 服务已启动", EN: "Echo service started"}
	Msg.Echo.EchoShort = Message{ZH: "启动 Echo 诊断服务", EN: "Start Echo diagnostic service"}
	Msg.Echo.Method = Message{ZH: "方法", EN: "Method"}
	Msg.Echo.URL = Message{ZH: "URL", EN: "URL"}
	Msg.Echo.Host = Message{ZH: "Host", EN: "Host"}
	Msg.Echo.RemoteAddr = Message{ZH: "远程地址", EN: "Remote Addr"}
	Msg.Echo.Proto = Message{ZH: "协议", EN: "Proto"}
	Msg.Echo.Headers = Message{ZH: "请求头", EN: "Headers"}

}

// registerPingMessages loads its message group into Msg.
func registerPingMessages() {
	Msg.Ping.PingShort = Message{ZH: "测试到服务器的连通性", EN: "Test connectivity to the server"}
	Msg.Ping.Disconnected = Message{ZH: "隧道连接断开", EN: "tunnel disconnected"}
	Msg.Ping.NotServedByTun = Message{
		ZH: "请求未到达隧道服务，域名可能被防火墙/负载均衡拦截",
		EN: "request did not reach the tunnel service; the domain may be blocked by a firewall/load balancer",
	}
	Msg.Ping.GatewayError = Message{ZH: "网关错误: HTTP %s", EN: "gateway error: HTTP %s"}
	Msg.Ping.ServiceError = Message{ZH: "隧道内服务错误: %s", EN: "tunneled service error: %s"}
}

// registerEchoDiagnosticsMessages loads its message group into Msg.
func registerEchoDiagnosticsMessages() {
	Msg.Echo.PingResultOK = Message{ZH: "HTTP %s -- %d ms\n", EN: "HTTP %s -- %d ms\n"}
	Msg.Echo.PingResultErr = Message{ZH: "HTTP %s -- %d ms（错误: %v）\n", EN: "HTTP %s -- %d ms (err: %v)\n"}
	Msg.Echo.InvalidPortNumber = Message{
		ZH: "无效端口号 %d（端口需在 1-65535 之间）",
		EN: "invalid port number %d (port must be between 1 and 65535)",
	}
	Msg.Echo.IntervalMustBePositive = Message{ZH: "间隔必须为正数，当前为 %d 毫秒", EN: "interval must be positive, got %d ms"}
	Msg.Echo.InvalidPingURI = Message{ZH: "无效 URI %q（需要包含协议和主机，例如 https://example.com）", EN: "invalid URI %q (must include scheme and host, e.g. https://example.com)"}

}

// registerConfigMessages loads its message group into Msg.
func registerConfigMessages() {
	Msg.Config.NoDefaultTunnel = Message{
		ZH: "未指定隧道 ID 且未设置默认隧道，请通过参数指定，或使用 'devbridge set' 设置默认隧道",
		EN: "tunnel ID not specified and no default tunnel set, please specify via argument " +
			"or use 'devbridge set' to set default",
	}
	Msg.Config.KeyNotFound = Message{ZH: "配置项不存在", EN: "key not found"}

}

// registerConnectMessages loads its message group into Msg.
func registerConnectMessages() {
	Msg.Connect.HostShort = Message{ZH: "通过 DevBridge 隧道托管本地服务", EN: "Host local service through DevBridge tunnel"}
	Msg.Connect.HostLong = Message{
		ZH: `通过出站连接把本地端口注册到 DevBridge，并在隧道上转发公网访问请求。

转发到本地服务时，网关按反向代理惯例处理请求头：
  Host               原样透传访客的隧道域名，不改写为回环地址
  X-Forwarded-For    保留访客已有链，并在其后追加直连客户端地址
  X-Real-IP          始终为直连网关的对端地址
  X-Forwarded-Proto  访客使用的协议（https）
  X-Forwarded-Host   访客原始 Host
  X-Forwarded-Port   访客连接端口；Host 未带端口时为 443

X-Forwarded-Proto、X-Forwarded-Host、X-Forwarded-Port 由网关覆盖写入，访客无法伪造；
X-Forwarded-For 左侧元素来自访客，不可信，仅最右侧（X-Real-IP）经过校验。
详见 Host 指南中的「转发到本地服务的请求头」。`,
		EN: `Register local ports with DevBridge over an outbound connection and forward public requests through the tunnel.

When forwarding to the local service, the gateway handles request headers as a reverse proxy does:
  Host               forwarded unchanged (the visitor's tunnel host), never rewritten to a loopback address
  X-Forwarded-For    keeps the visitor's chain and appends the direct client address
  X-Real-IP          always the peer address that reached the gateway
  X-Forwarded-Proto  the scheme the visitor used (https)
  X-Forwarded-Host   the visitor's original Host
  X-Forwarded-Port   the port the visitor connected to, defaulting to 443 when Host carries none

X-Forwarded-Proto, X-Forwarded-Host and X-Forwarded-Port are set by the gateway and cannot be forged.
X-Forwarded-For keeps visitor-supplied entries on the left, which are unauthenticated; only the rightmost
entry (X-Real-IP) is verified. See "Request headers forwarded to the local service" in the Host guide.`,
	}
	Msg.Connect.ConnectShort = Message{
		ZH: "启动发送端，连接网关并等待端口转发请求",
		EN: "Start sender, connect to gateway and wait for port forwarding requests",
	}
	Msg.Connect.FlagPorts = Message{
		ZH: "本地服务端口列表（可重复指定）；指定隧道 ID 时用这些端口替换隧道的端口配置，并以静态模式托管；不指定隧道 ID 时创建临时隧道（-1 表示所有端口）",
		EN: "Local server port numbers (repeatable); with a tunnel ID, replaces the tunnel's configured ports and hosts them in static mode; " +
			"without a tunnel ID, creates a temporary tunnel (use -1 for all ports)",
	}
	Msg.Connect.FlagDescription = Message{ZH: "新隧道描述", EN: "Description for new tunnel"}
	Msg.Connect.FlagExpiration = Message{ZH: "隧道有效期（小时, 1-720）", EN: "Tunnel expiration (hours, 1-720)"}
	Msg.Connect.FlagHostToken = Message{
		ZH: "Host 专用 JWT 令牌（跳过 API 令牌签发和端口查询）",
		EN: "JWT token for host (skip API token and port lookup)",
	}
	Msg.Connect.FlagHostAPIKey = Message{
		ZH: "Host 专用 API Key（跳过令牌，WebSocket 使用 X-API-Key 认证）",
		EN: "API key for host (skip TunnelToken, use X-API-Key for WebSocket auth)",
	}
	Msg.Connect.FlagConnectToken = Message{
		ZH: "Connect 专用 JWT 令牌（跳过 API 令牌签发和端口查询）",
		EN: "JWT token for connect (skip API token and port lookup)",
	}
	Msg.Connect.FlagConnectAPIKey = Message{
		ZH: "Connect 专用 API Key（跳过令牌，WebSocket 使用 X-API-Key 认证）",
		EN: "API key for connect (skip TunnelToken, use X-API-Key for WebSocket auth)",
	}
	Msg.Connect.PortsRequired = Message{
		ZH: "至少需要通过 -p/--ports 指定一个端口",
		EN: "at least one port must be specified via -p/--ports",
	}
	Msg.Connect.InvalidPortNumber = Message{
		ZH: "无效端口号: %d（有效范围 1-65535，-1 表示所有端口）",
		EN: "invalid port number: %d (valid range: 1-65535, or -1 for all ports)",
	}
	Msg.Connect.TokenRequiresTunnelID = Message{ZH: "使用 --token 时必须提供隧道 ID", EN: "tunnelID is required when using --token"}
	Msg.Connect.HostTokenFailed = Message{ZH: "获取 Host 令牌失败", EN: "failed to get host token"}
	Msg.Connect.ConnectTokenFailed = Message{ZH: "获取 Connect 令牌失败", EN: "failed to get connect token"}
	Msg.Connect.ListPortsFailed = Message{ZH: "查询端口列表失败", EN: "failed to list ports"}
	Msg.Connect.NoPortsConfigured = Message{ZH: "隧道 %s 未配置端口", EN: "no ports configured for tunnel %s"}
	Msg.Connect.NoTunnelIDNoPorts = Message{
		ZH: "未指定隧道 ID 且未提供 -p；请设置默认隧道（devbridge set）或通过 -p 创建临时隧道",
		EN: "no tunnelID and no -p specified; either set a default tunnel (tunnel set) " +
			"or pass -p to create a temporary tunnel",
	}
	Msg.Connect.CreatePortFailed = Message{ZH: "创建端口 %d（隧道 %s）失败: %w", EN: "failed to create port %d for tunnel %s: %w"}
	Msg.Connect.TunnelIDRequired = Message{ZH: "必须提供隧道 ID（未设置默认隧道）", EN: "tunnelID is required (no default tunnel set)"}
	Msg.Connect.TunnelCreated = Message{ZH: "隧道创建成功: %s\n", EN: "Created tunnel: %s\n"}
	Msg.Connect.TokenModePortsNote = Message{
		ZH: "注意：--token 模式下 --ports 会被忽略，端口将从网关获取",
		EN: "Note: --ports is ignored in --token mode, ports will be fetched from gateway",
	}
}
