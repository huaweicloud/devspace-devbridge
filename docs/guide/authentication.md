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

The CLI opens a browser to walk you through authentication and saves your login credentials to a protected local credential store. This store uses the system keyring; when the keyring is unavailable, it falls back to a configuration file.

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
