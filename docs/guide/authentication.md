---
title: Login and credentials
description: Log in to DevBridge interactively or with an API key.
---

# Login and credentials

<p class="lead">Before you create, host, or connect to a tunnel, log in with the DevBridge CLI.</p>

## Interactive login

For personal development environments, prefer interactive login:

```bash
devbridge auth login
```

The CLI opens a browser to walk you through authentication and saves your login credentials to a protected local credential store. It writes to the system keyring first (with a short retry for transient errors). If the keyring is unavailable or the write still fails, it falls back to `~/.huawei/devbridge/credentials` with owner-only permissions (`0600`) and prints a one-time warning with the file path. That fallback file is **not encrypted**; keep it private.

On read, a valid keyring credential wins. If the keyring has no credential or returns a system error, the CLI falls back to the local credential file (and to credentials left in `config.yaml` by older versions). A successful keyring write removes the local fallback copy, and `devbridge auth logout` clears both the keyring credential and local credential file.

## Using an API key

For dedicated service accounts or automated tasks, you can log in directly with an API key:

The safest way is to inject the key without putting it in the command line:

```bash
# Environment variable (for example, populated by your secrets manager)
export HW_API_KEY="your-api-key"
devbridge auth login

# Or pipe the key through stdin
printf '%s' "$HW_API_KEY" | devbridge auth login
```

`auth login` checks `--api-key` first, then `HW_API_KEY`, then a non-terminal stdin.
The `--api-key` flag remains available for compatibility, but a key in the command line is
visible in shell history and process arguments (`ps` / `/proc/<pid>/cmdline`).
Don't write a real API key directly into commands, scripts, or pipeline definitions. Inject it
through a protected environment variable or a secrets service instead.

### Get an API key

You can create and manage API keys on the DevBridge management page:

> **API key management page**: <https://devstation.connect.huaweicloud.com/space/devbridge?tab=apikey>

After creating a new API key on that page, copy it and inject it through the `HW_API_KEY` environment variable.

## Headless and container environments

In environments without a desktop or browser, such as containers, SSH sessions, and CI runners, use an API key instead of interactive login.

On Linux, when neither `DISPLAY` nor `WAYLAND_DISPLAY` is set, `devbridge auth login` detects the missing graphical session, skips opening a browser, and immediately exits with a hint that includes the API key management page and the `HW_API_KEY` / stdin options. When a graphical session exists but no browser can be opened, or the login callback times out, the CLI also prints the API key guidance.

When no D-Bus session bus is available, the CLI skips the system keyring instead of trying to autolaunch a session bus, and uses the local credential file (`~/.huawei/devbridge/credentials`). Use `dbus-run-session -- <command>` if you want the system keyring on such hosts.

For automated or sandboxed environments:

```bash
export HW_API_KEY="your-api-key"
devbridge auth login

# Or avoid shell history as well by piping the key on stdin:
printf '%s' "$HW_API_KEY" | devbridge auth login
```

You can create an API key in advance on the [API key management page](https://devstation.connect.huaweicloud.com/space/devbridge?tab=apikey), inject it as a protected environment variable in CI, and avoid interactive login entirely.

## Check login status

```bash
devbridge auth status
```

The status command confirms whether the current identity and credentials are valid; it does not print the full API key.

## Log out

```bash
devbridge auth logout
```

Logging out clears the login credentials saved by the CLI, but does not delete the tunnels you've created.

Don't delete the configuration directory as a substitute for logging out, unless the CLI no longer runs and you're sure you don't need to preserve local state.

## Credential usage principles

- Use interactive login on personal terminals.
- Use an API key for automated tasks, injected through an environment variable.
- Don't pass API keys through chat, logs, or support tickets.
- Don't commit `~/.huawei/devbridge`.
- If you suspect credentials have leaked, log out, revoke them, and reissue immediately.
- Host and Connect tokens are scoped to their corresponding tunnel and connection direction.

## Next steps

- [Create and manage tunnels](./tunnels.md)
- [Host local services](./host.md)
