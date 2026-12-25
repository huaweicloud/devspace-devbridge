module huawei.com/devbridge

go 1.26.0

require (
	github.com/cli/browser v1.3.0
	github.com/godbus/dbus/v5 v5.1.0
	github.com/huaweicloud/devspace-devbridge/go-sdk v0.0.0
	github.com/mattn/go-isatty v0.0.20
	github.com/spf13/cobra v1.9.1
	github.com/zalando/go-keyring v0.2.6
	golang.org/x/sys v0.26.0
	golang.org/x/term v0.25.0
	gopkg.in/yaml.v3 v3.0.1
)

require (
	al.essio.dev/pkg/shellescape v1.5.1 // indirect
	github.com/coder/websocket v1.8.13 // indirect
	github.com/danieljoos/wincred v1.2.2 // indirect
	github.com/inconshreveable/mousetrap v1.1.0 // indirect
	github.com/kr/text v0.2.0 // indirect
	github.com/microsoft/dev-tunnels-ssh/src/go v0.0.0-20260505220316-5cb2dda2f200 // indirect
	github.com/spf13/pflag v1.0.6 // indirect
	gopkg.in/check.v1 v1.0.0-20201130134442-10cb98267c6c // indirect
)

replace github.com/huaweicloud/devspace-devbridge/go-sdk => ../go-sdk
