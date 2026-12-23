---
title: Changelog
description: Changes to the DevBridge CLI and related services.
---

# Changelog

## 2026-12-23 (1.0.0-release)

### Added

- `delete`, `delete-all`, and `port delete` now require confirmation before deleting: interactive terminals decline by default and only proceed on `y`/`yes`; `--yes` / `-y` skips the prompt; non-interactive sessions (scripts/CI) fail safely without `--yes` and nothing is deleted (issues #45, #80, #84).
- `devbridge show` now reports a **Host online status** field for checking whether a tunnel currently has a Host connection (issue #50).

### Changes

- `ping` now keeps probing after a failed attempt instead of exiting, and continues according to `--interval` until SIGINT/SIGTERM (aligned with `devtunnel ping`). The exit code reflects probe outcomes, as with ICMP ping: 0 when every probe succeeded, 1 when any probe failed (e.g. tunnel disconnected / gateway error / request did not reach the tunnel service). A one-shot mode is no longer offered; scripts and CI should rely on the exit code of the persistent command (optionally wrapped in `timeout`) (issue #86).
- The tunnel skill's `db_ping` uses `timeout ${DB_PING_SECONDS:-3}` around the persistent ping and judges connectivity by the exit code; `DB_PING_SECONDS=0` passes the command through for interactive observation.

### Improvements

- Host port hot-reload: a running Host refreshes its port set on demand (effective in about 1s), so `port create` / `port update` / `port delete` no longer require a Host restart; the static port mode (`host -p`) still requires a restart, and the CLI prints an explicit hint with a copyable restart command (issue #50).
- Login now detects environments without a browser (headless/container) and guides users to `--api-key` login; login timeouts use dedicated guidance instead of falsely reporting "no available browser" (issue #83).
- Aligned rate-limit semantics: unified 429/rate-limit wording across docs, plus improved CLI labels and SDK WebSocket 4001 backoff hints (issue #48).
- HTTP 40400 (version too low) errors now append an actionable one-click upgrade guide (issue #42).

### Fixes

- Fixed a `connect` session being closed immediately by a residual `defer`.
- Fixed `install.ps1 -Help` continuing with the installation flow after printing help (issue #51).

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
