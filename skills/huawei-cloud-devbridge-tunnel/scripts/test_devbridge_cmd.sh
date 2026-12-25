#!/bin/bash
# Tests for db_ping and delete wrappers: timeout/exit codes and --yes passthrough.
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
case "$*" in
    "ping --help") echo "Flags: --interval int"; exit 0 ;;
    "delete --help") echo "Flags: --yes -y"; exit 0 ;;
    "delete-all --help") echo "Flags: --yes -y"; exit 0 ;;
    "port delete --help") echo "Flags: --port-number --yes -y"; exit 0 ;;
esac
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

# Case 5: db_delete with --yes appends the CLI --yes flag after confirmation.
reset_args
db_delete abcd2345 --yes >/dev/null 2>&1
assert_eq "db_delete --yes rc=0" 0 $?
assert_contains "db_delete passes --yes" "delete abcd2345 --yes" "$(args_log)"

# Case 6: db_delete_all with --yes appends the CLI --yes flag.
reset_args
db_delete_all --yes >/dev/null 2>&1
assert_eq "db_delete_all --yes rc=0" 0 $?
assert_contains "db_delete_all passes --yes" "delete-all --yes" "$(args_log)"

# Case 7: db_port_delete with --yes passes the port flag and --yes.
reset_args
db_port_delete abcd2345 -p 8080 --yes >/dev/null 2>&1
assert_eq "db_port_delete --yes rc=0" 0 $?
assert_contains "db_port_delete passes port and --yes" "port delete abcd2345 --port-number 8080 --yes" "$(args_log)"

# Case 8: non-interactive delete without --yes is refused before any CLI call.
reset_args
db_delete abcd2345 </dev/null >/tmp/devbridge-cmd-delete-out 2>&1
assert_eq "db_delete non-interactive without --yes refused" 3 $?
assert_eq "db_delete refused before calling CLI" "" "$(args_log)"
assert_contains "db_delete refusal message" "not confirmed" "$(cat /tmp/devbridge-cmd-delete-out)"

if [ "$FAILURES" -ne 0 ]; then
    echo "FAILED: $FAILURES case(s)" >&2
    exit 1
fi
echo "All skill script tests passed."
