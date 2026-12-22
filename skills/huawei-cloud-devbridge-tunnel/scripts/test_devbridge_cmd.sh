#!/bin/bash
# Tests for db_ping: persistent probing under timeout, exit-code semantics.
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
export STUB_ARGS_FILE STUB_EXIT STUB_SLEEP DB_PING_SECONDS
STUB_BIN="$TMP_DIR/bin"
mkdir -p "$STUB_BIN"

cat > "$STUB_BIN/devbridge" <<'EOF'
#!/bin/bash
echo "$*" >> "$STUB_ARGS_FILE"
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

# Case 1: healthy persistent ping runs the full timeout window (rc=124 from
# timeout means probes kept running with no failure) and db_ping maps it to 0.
reset_args
STUB_EXIT=0 STUB_SLEEP=5 DB_PING_SECONDS=1
out=$(db_ping "https://example.test/ping" 2>&1)
assert_eq "healthy ping under timeout rc=0" 0 $?
assert_contains "timeout message shown" "timeout" "$out"
assert_contains "no --count flag passed" "|ping https://example.test/ping|" "|$(args_log)|"

# Case 2: ping itself fails (rc != 0): db_ping propagates the failure code.
reset_args
STUB_EXIT=2 STUB_SLEEP="" DB_PING_SECONDS=1
db_ping "https://example.test/ping" >/dev/null 2>&1
assert_eq "failing ping rc propagated" 2 $?

# Case 3: DB_PING_SECONDS=0 passes the persistent command through unchanged.
reset_args
STUB_EXIT=0 STUB_SLEEP="" DB_PING_SECONDS=0
db_ping "https://example.test/ping" >/dev/null 2>&1
assert_eq "persistent mode rc=0" 0 $?
assert_contains "persistent mode passes URI" "|ping https://example.test/ping|" "|$(args_log)|"

# Case 4: missing URI returns 1 with an error.
reset_args
out=$(db_ping 2>&1)
assert_eq "missing URI rc=1" 1 $?
assert_contains "missing URI error" "ERROR" "$out"

if [ "$FAILURES" -ne 0 ]; then
    echo "FAILED: $FAILURES case(s)" >&2
    exit 1
fi
echo "All db_ping tests passed."
