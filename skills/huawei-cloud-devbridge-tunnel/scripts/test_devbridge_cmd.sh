#!/bin/bash
# Tests for the db_ping one-shot capability probe and legacy timeout fallback.
set -u

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
CMD_SCRIPT="$SCRIPT_DIR/devbridge_cmd.sh"
TMP_BASE="${TMPDIR:-/tmp}"
[ -d "$TMP_BASE" ] || TMP_BASE=/tmp
TMP_DIR="$(mktemp -d "$TMP_BASE/devbridge-cmd-test.XXXXXX" 2>/dev/null)" || \
    TMP_DIR="$(mktemp -d "${PWD}/.devbridge-cmd-test.XXXXXX")"
trap 'rm -rf "$TMP_DIR"' EXIT

FAILURES=0
STUB_ARGS_FILE="$TMP_DIR/args.log"
export STUB_ARGS_FILE STUB_MODE STUB_EXIT STUB_SLEEP DB_PING_SECONDS DB_PING_COUNT
STUB_BIN="$TMP_DIR/bin"
mkdir -p "$STUB_BIN"

cat > "$STUB_BIN/devbridge" <<'EOF'
#!/bin/bash
echo "$*" >> "$STUB_ARGS_FILE"
if [ "${1:-}" = "ping" ] && [ "${2:-}" = "--help" ]; then
    if [ "$STUB_MODE" = "new" ]; then
        echo "Flags: --interval int --count int"
    else
        echo "Flags: --interval int"
    fi
    exit 0
fi
if [ "$STUB_MODE" = "old" ] && [ "${1:-}" = "ping" ] && [ "${2:-}" = "--count" ]; then
    echo "Error: unknown flag: --count" >&2
    exit 2
fi
if [ -n "${STUB_SLEEP:-}" ]; then
    sleep "$STUB_SLEEP"
fi
echo "ping output"
exit "${STUB_EXIT:-0}"
EOF
chmod +x "$STUB_BIN/devbridge"
export PATH="$STUB_BIN:$PATH"

# shellcheck source=/dev/null
source "$CMD_SCRIPT"

assert_eq() {
    local desc="$1" expected="$2" actual="$3"
    if [ "$expected" != "$actual" ]; then
        echo "FAIL: $desc (expected=$expected actual=$actual)" >&2
        FAILURES=$((FAILURES + 1))
    else
        echo "PASS: $desc"
    fi
}

assert_contains() {
    local desc="$1" needle="$2" haystack="$3"
    if ! printf '%s' "$haystack" | grep -q -- "$needle"; then
        echo "FAIL: $desc (missing '$needle' in '$haystack')" >&2
        FAILURES=$((FAILURES + 1))
    else
        echo "PASS: $desc"
    fi
}

reset_args() { : > "$STUB_ARGS_FILE"; }
args_log() { tr '\n' '|' < "$STUB_ARGS_FILE"; }

# Case 1: new CLI with --count uses --count and propagates exit code 0.
reset_args
STUB_MODE=new STUB_EXIT=0 STUB_SLEEP="" DB_PING_SECONDS="" DB_PING_COUNT=2
out=$(db_ping "https://example.test/ping" 2>&1)
assert_eq "new CLI success rc=0" 0 $?
assert_contains "new CLI passes --count 2" "ping --count 2 https://example.test/ping" "$(args_log)"

# Case 2: new CLI with --count propagates a failing probe exit code.
reset_args
STUB_MODE=new STUB_EXIT=1 STUB_SLEEP="" DB_PING_SECONDS="" DB_PING_COUNT=""
db_ping "https://example.test/ping" >/dev/null 2>&1
assert_eq "new CLI failure rc=1" 1 $?

# Case 3: old CLI without --count falls back to timeout; rc=124 means OK.
reset_args
STUB_MODE=old STUB_SLEEP=5 STUB_EXIT=0 DB_PING_SECONDS=1 DB_PING_COUNT=""
out=$(db_ping "https://example.test/ping" 2>&1)
assert_eq "old CLI timeout fallback rc=0" 0 $?
assert_contains "old CLI timeout message" "timeout" "$out"
assert_contains "old CLI does not call --count" "|ping https://example.test/ping|" "|$(args_log)"

# Case 4: old CLI fallback propagates the real ping exit code.
reset_args
STUB_MODE=old STUB_EXIT=2 STUB_SLEEP="" DB_PING_SECONDS=1 DB_PING_COUNT=""
db_ping "https://example.test/ping" >/dev/null 2>&1
assert_eq "old CLI real failure rc=2" 2 $?

# Case 5: DB_PING_SECONDS=0 keeps persistent observation without --count.
reset_args
STUB_MODE=new STUB_EXIT=0 STUB_SLEEP="" DB_PING_SECONDS=0 DB_PING_COUNT=""
db_ping "https://example.test/ping" >/dev/null 2>&1
assert_eq "persistent mode rc=0" 0 $?
assert_contains "persistent mode skips --count" "|ping https://example.test/ping|" "|$(args_log)"

# Case 6: missing URI returns 1 with an error.
reset_args
out=$(db_ping 2>&1)
assert_eq "missing URI rc=1" 1 $?
assert_contains "missing URI error" "ERROR" "$out"

if [ "$FAILURES" -ne 0 ]; then
    echo "FAILED: $FAILURES case(s)" >&2
    exit 1
fi
echo "All db_ping tests passed."