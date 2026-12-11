/*
 * Copyright (c) Huawei Technologies Co., Ltd. 2026-2027. All rights reserved.
 */

package i18n

// Messages aggregates every user-facing message group used by the CLI.
type Messages struct {
	Auth    AuthMessages
	Tunnel  TunnelMessages
	Port    PortMessages
	Common  CommonMessages
	Limits  LimitsMessages
	Echo    EchoMessages
	Ping    PingMessages
	Config  ConfigMessages
	Connect ConnectMessages
}

type ConnectMessages struct {
	HostShort             Message
	ConnectShort          Message
	FlagPorts             Message
	FlagDescription       Message
	FlagExpiration        Message
	FlagHostToken         Message
	FlagHostAPIKey        Message
	FlagConnectToken      Message
	FlagConnectAPIKey     Message
	PortsRequired         Message
	InvalidPortNumber     Message
	TokenRequiresTunnelID Message
	HostTokenFailed       Message
	ConnectTokenFailed    Message
	ListPortsFailed       Message
	NoPortsConfigured     Message
	NoTunnelIDNoPorts     Message
	CreatePortFailed      Message
	TunnelIDRequired      Message
	TunnelCreated         Message
	TokenModePortsNote    Message
}

type AuthMessages struct {
	LoginSuccess        Message
	LogoutSuccess       Message
	LogoutShort         Message
	NotLoggedIn         Message
	StatusShort         Message
	UserName            Message
	OpenBrowser         Message
	BrowserOpened       Message
	NoBrowserHint       Message
	LoginShort          Message
	LoggedInHuaweiCloud Message
	LoginErrorHint      Message
	LoginFailed         Message
	APIKeyInvalid       Message
	MissingAPIKey       Message
	LoginTimeout        Message
	ErrorCodeMsg        Message
	NoCredential        Message
	VerifyRequestFailed Message
	VerifyAPIKeyFailed  Message
	VerifyResponseRead  Message
	VerifyUnexpected    Message
	LoadConfigFailed    Message
}

type TunnelMessages struct {
	TunnelID              Message
	TunnelExpiration      Message
	PortCount             Message
	TunnelUpdated         Message
	TunnelDeleted         Message
	TunnelDeletedAll      Message
	TunnelNotFound        Message
	TunnelDescInvalid     Message
	TunnelNameInvalid     Message
	TunnelListEmpty       Message
	ListShort             Message
	CreateShort           Message
	ShowShort             Message
	UpdateShort           Message
	DeleteShort           Message
	DeleteAllShort        Message
	SetShort              Message
	UnsetShort            Message
	DefaultTunnelSet      Message
	DefaultTunnelUnset    Message
	DefaultTunnelCleared  Message
	TokenIssueShort       Message
	Scope                 Message
	Token                 Message
	HostConnectionCount   Message
	ClientConnectionCount Message
	TotalUploadBytes      Message
	TotalDownloadBytes    Message
	Name                  Message
	Description           Message
	CreateFailed          Message
	UpdateFailed          Message
	FlagDescription       Message
	FlagExpiration        Message
	FlagName              Message
	FlagScope             Message
	FlagYes               Message
	ConfirmDeleteAll      Message
	DeleteAborted         Message
	ConfirmNonInteractive Message
}

type PortMessages struct {
	Protocol              Message
	AllowAnonymous        Message
	PortCreated           Message
	PortUpdated           Message
	PortListEmpty         Message
	Port                  Message
	TunnelID              Message
	PortCreateShort       Message
	PortListShort         Message
	PortShowShort         Message
	PortUpdateShort       Message
	PortDeleteShort       Message
	PortShort             Message
	FlagPortNumber        Message
	FlagPortRequired      Message
	FlagProtocol          Message
	FlagAllowAnon         Message
	FlagDenyAnon          Message
	FlagAllowAnonConflict Message
	DeleteSuccess         Message
	InvalidProtocol       Message
	AddFailed             Message
	DeleteFailed          Message
}

type CommonMessages struct {
	VersionInfo         Message
	Day                 Message
	Days                Message
	Hour                Message
	Hours               Message
	Expired             Message
	AuthCommands        Message
	FlagAPIKey          Message
	FlagVerbose         Message
	FlagEchoPort        Message
	FlagInterface       Message
	FlagPingInterval    Message
	UpdateLabel         Message
	UpgradeRequiredHint Message
}

type LimitsMessages struct {
	LimitsShort                     Message
	ActiveTunnels                   Message
	MaxTunnels                      Message
	MaxPortsPerTunnel               Message
	MaxHostsPerTunnel               Message
	MaxHTTPRequestsPerMinutePerPort Message
	MaxConnectionsPerPort           Message
	QuotaResetAt                    Message
	QuotaBytes                      Message
	Current                         Message
	MaxTunnelBandwidth              Message
}

type EchoMessages struct {
	EchoStarted            Message
	EchoShort              Message
	Method                 Message
	URL                    Message
	Host                   Message
	RemoteAddr             Message
	Proto                  Message
	Headers                Message
	PingResultOK           Message
	PingResultErr          Message
	InvalidPortNumber      Message
	IntervalMustBePositive Message
}

type PingMessages struct {
	PingShort      Message
	Disconnected   Message
	NotServedByTun Message
	GatewayError   Message
	ServiceError   Message
}

type ConfigMessages struct {
	NoDefaultTunnel Message
	KeyNotFound     Message
}

var Msg Messages
