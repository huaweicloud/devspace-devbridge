---
title: Changelog
description: Changes to the DevBridge CLI and related services.
---

# Changelog

## 2026-12-30

### Added

- `delete`, `delete-all`, and `port delete` now require confirmation before deleting: interactive terminals decline by default and only proceed on `y`/`yes`; `--yes` / `-y` skips the prompt; non-interactive sessions without `--yes` fail safely and nothing is deleted (issues #45, #80, #84).
- `devbridge show` now reports a **Host online status** field for checking whether a tunnel currently has a Host connection (issue #50).

### Changes

- `ping` behavior now matches `devtunnel ping`: it keeps probing until interrupted with `Ctrl+C` and exits with code 0 when all probes succeeded; a 4xx/5xx response from the tunneled service is not treated as a connection failure and probing continues; a network-level error exits immediately with code 1. A one-shot mode is no longer offered; scripts and CI can judge connectivity by the exit code (issue #86).
- The tunnel skill's `db_ping` follows the new `ping` behavior and judges connectivity by the exit code; setting `DB_PING_SECONDS=0` keeps continuous observation.
- Browser login redirects and API Key management links now use `https://developer.huaweicloud.com/devbridge/redirect` and `https://developer.huaweicloud.com/devbridge?tab=apikey`.
- Keyring read-fallback diagnostics are now debug-only and appear only with `-v` / `--verbose`, so environments without a system keyring no longer print a warning during normal login.

### Improvements

- A running Host now picks up port changes automatically: `port create` / `port update` / `port delete` no longer require a Host restart and usually take effect within about a second; static ports given with `host -p` still require a restart, and the CLI prints a clear hint with the restart command (issue #50).
- Login supports environments without a browser (headless/container) and guides users to `--api-key` login; login timeouts no longer falsely report "no available browser" (issue #83).
- Unified rate-limit documentation and error messages; the SDK now gives clearer backoff hints when a connection is rate-limited (issue #48).
- When the CLI version is too low (error code 40400), the error now includes a one-click upgrade guide (issue #42).
- `host <tunnel-id> -p` now reconciles the tunnel's port configuration first (creating missing ports, removing extra ones) before hosting in static-port mode, so ports stay consistent with the tunnel.
- `connect` now recognizes host offline and the `tunnel not found` condition seen during gateway restarts; once the tunnel is confirmed to exist, it reconnects with bounded backoff and restores local port mappings. Added `ErrHostOffline` (Go SDK).
- `auth login` now validates the API key against a dedicated namespace (NS) domain.

### Fixes

- `auth login` now accepts the API key from `HW_API_KEY` or non-terminal stdin (in addition to `--api-key`), so scripts no longer need to expose the key in process arguments; login guidance and setup/skill scripts prefer the environment-variable or stdin path.
- Credential storage now retries transient keyring writes, falls back to an owner-only (`0600`) local credential file with a one-time warning, cleans stale fallback credentials after a successful keyring write, and removes both keyring and file credentials on logout.
- Fixed `connect` sessions possibly closing immediately after being established.
- Fixed `install.ps1 -Help` continuing the installation flow after printing help (issue #51).
- Fixed Go SDK: a duplicate-host condition on the Host's first connection was wrongly treated as fatal and stopped reconnection.
- Fixed Windows terminal detection to use `term/isatty`, fixing confirmation prompts and piped stdin, and correcting system language (LANGID) detection.
- Fixed CLI: the delete confirmation prompt is now written to stderr so it no longer pollutes a command's standard output.
- Linux keyring detection now authenticates its D-Bus session connection and verifies `org.freedesktop.secrets` ownership or activatability before issuing calls; environments with a session bus but no Secret Service fall back to the local credential file, so `auth logout` succeeds without crashing.

## 2026-11-23

### Added

- Go SDK (v0.1.0-release):
  - Tunnel management: create, query, update, delete
  - Port management: create, query, update, delete
  - Token issuance: Host / Connect tokens
  - Host hosting: forward local ports via WebSocket + SSH tunnel, with `OnReady` callback and automatic reconnection
  - Connect connection: connect to a remote tunnel and establish local port mappings, with `OnReady` callback and automatic reconnection
  - Client configuration: API key, custom gateway address, custom HTTP client, WebSocket handshake headers, output control
  - Error handling: sentinel errors (`ErrMissingAPIKey`, `ErrTunnelNotFound`, `ErrDuplicateHost`, `ErrQuotaExceeded`, etc.) and `IsAPIError` for business error codes
  - i18n support via `DEVBRIDGE_LANG` environment variable

## 2026-11-06

### Improvements

- Reports the client version and prompts for an upgrade (with a one-click install command) when the version is below the minimum required.
- `ping` now distinguishes a network failure from an error returned by the tunneled service; a 4xx/5xx from the service is treated as a normal response and probing continues.

### Fixes

- Fixed a reconnect storm that could occur after a connection dropped.
- Fixed a resource leak in long-running `ping` sessions.
- Fixed `--allow-anonymous` / `--deny-anonymous` flag handling.
- The installer now verifies the package before extracting it.

### Removed

- Removed the client-side version self-check.
- Removed the `config get/set/unset` command.

## 2026-09-21

### Improvements

- Added the `config` command for viewing and customizing gateway connection settings.
- Switched the default gateway address and SNI domain to `devbridge-s2.hwtunnel.com`.
- Added full-port hosting (port `-1`), which requires an API key in the DevBox use case.
- A tunnel now allows only one Host connection at a time and returns a clearer error for duplicate connections.

## 2026-08-31

### Improvements

- Migrated authentication from AK/SK to API keys, and added the `--api-key` flag and `HW_API_KEY` environment variable.
- Login credentials are now stored primarily in the operating system keyring.
- `host` and `connect` now support API key authentication and the default tunnel.
- `connect --token` mode now requires an explicit tunnel ID.
- `devbridge show` now reports Host/Connect connection counts and upload/download traffic.
- Added an API key management page for creating, viewing, and deleting API keys online, organized by DevBridge and DevBox use cases.

### Removed

- Removed the AK/SK login flags (`--access-key`, `--secret-key`, `--security-token`).
- Removed the JSON output flag from the `list` and `port list` commands.
- Removed the `--huaweicloud` flag and the `loginType` parameter.

## 2026-08-11

### Improvements

- Added the `limits` command to view your account quota and current usage.
- Added the `echo` and `ping` debug tools for verifying the tunnel link.
- Added a global `-v` / `--verbose` flag to enable debug-level logging.

## 2026-07-31

### Improvements

- Added Bash and PowerShell installation, supporting x86-64 and ARM64.
- Added interactive, AK/SK, and temporary-credential login, along with login-status and logout commands.
- Added tunnel management (create, list, view, update, delete), token issuance, and default-tunnel support.
- Added port create, list, view, update, and delete operations, with protocol selection and anonymous access control.
- Added Host support for multiple local ports, temporary tunnel creation, and automatic reconnection.
- Added Connect support for local port mapping and automatic reconnection.
- Added REST APIs for tunnels and ports, with corresponding error codes.
