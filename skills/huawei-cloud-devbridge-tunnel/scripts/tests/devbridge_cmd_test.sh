#!/bin/bash
# devbridge_cmd.sh 回归测试
#
# 覆盖 Issue #46 的核心诉求：
#   1. 脚本内部不再使用 eval 拼接命令；
#   2. 注入字符串（';'、'`'、'$()'）不会被 shell 执行，只作为普通参数传给 CLI；
#   3. 含空格/分号的参数按单个 argv 元素到达 CLI；
#   4. 自动纠错（缺失必填 flag）仍在数组上工作；
#   5. 非法 tunnel ID 在入口被拒绝。
#
# 用法: bash skills/huawei-cloud-devbridge-tunnel/scripts/tests/devbridge_cmd_test.sh
set -o pipefail

TEST_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
SCRIPT_PATH="$(cd "$TEST_DIR/.." && pwd)/devbridge_cmd.sh"
WORK="$(mktemp -d "${TMPDIR:-/tmp}/devbridge-cmd-test.XXXXXX")"
trap 'rm -rf "$WORK"' EXIT

MOCK_BIN="$WORK/bin"
LOG_FILE="$WORK/calls.log"
STATE_FILE="$WORK/state"
mkdir -p "$MOCK_BIN"
: > "$LOG_FILE"

cat > "$MOCK_BIN/devbridge" <<'MOCK'
#!/bin/bash
{
    echo "CALL"
    for a in "$@"; do printf 'ARG:%s\n' "$a"; done
} >> "$DB_TEST_LOG"

for a in "$@"; do
    if [ "$a" = "--help" ]; then
        cat <<'HELP'
Usage:
  devbridge [command]

Flags:
  -d, --description string
  -e, --expiration string
      --region string
      --protocol string
      --port-number int
      --allow-anonymous
      --deny-anonymous
HELP
        exit 0
    fi
done

# 模拟“新版本新增必填 flag”：首次调用失败，第二次成功
if [ "${DB_TEST_FAIL_ONCE:-0}" = "1" ] && [ ! -f "$DB_TEST_STATE" ]; then
    : > "$DB_TEST_STATE"
    echo 'required flag(s) "region" not set' >&2
    exit 1
fi

case "$1 $2" in
    "create "*) printf 'Tunnel ID:            noa56s7x\n' ;;
esac
exit 0
MOCK
chmod +x "$MOCK_BIN/devbridge"
export DB_TEST_LOG="$LOG_FILE"
export DB_TEST_STATE="$STATE_FILE"
export PATH="$MOCK_BIN:$PATH"

# shellcheck source=/dev/null
source "$SCRIPT_PATH"

PASSED=0
FAILED=0
pass() { echo "ok   - $1"; PASSED=$((PASSED + 1)); }
fail() { echo "FAIL - $1"; FAILED=$((FAILED + 1)); }
assert_no_file() { if [ -e "$1" ]; then fail "$2: 期望不创建 $1"; else pass "$2"; fi; }
assert_log_has() { if grep -qxF -- "$1" "$LOG_FILE"; then pass "$2"; else fail "$2（未找到: $1）"; fi; }
assert_rc() { if [ "$1" -eq "$2" ]; then pass "$3"; else fail "$3（rc=$1，期望 $2）"; fi; }
reset_log() { : > "$LOG_FILE"; rm -f "$STATE_FILE"; }

echo "== 1. 源码不得残留 eval 拼接 =="
if grep -qE '(^|[^_[:alnum:]])eval[[:space:]]' "$SCRIPT_PATH"; then
    fail "devbridge_cmd.sh 仍包含 eval 调用"
else
    pass "devbridge_cmd.sh 不含 eval 调用"
fi

echo "== 2. 注入字符串被 tunnel ID 校验拦截 =="
reset_log
MARK="$WORK/pwned-show"
db_show "abc12345; touch $MARK" >/dev/null 2>&1
rc=$?
assert_rc "$rc" 1 "db_show 拒绝非法 tunnel ID"
assert_no_file "$MARK" "db_show 未执行注入命令"

MARK="$WORK/pwned-update"
db_update "abc12345; touch $MARK" -d "x" >/dev/null 2>&1
rc=$?
assert_rc "$rc" 1 "db_update 拒绝非法 tunnel ID"
assert_no_file "$MARK" "db_update 未执行注入命令"

echo "== 3. 含空格/分号的参数按单个 argv 元素传递 =="
reset_log
MARK="$WORK/pwned-create-desc"
out=$(db_create "name with space" -d "desc; touch $MARK" 2>&1)
rc=$?
assert_rc "$rc" 0 "db_create 正常返回"
if [ "$out" = "noa56s7x" ]; then pass "db_create 解析出 tunnel ID"; else fail "db_create 解析 tunnel ID 失败: $out"; fi
assert_log_has "ARG:name with space" "db_create 名称作为单参数传递"
assert_log_has "ARG:desc; touch $MARK" "db_create 描述作为单参数传递"
assert_no_file "$MARK" "db_create 未执行注入命令"

reset_log
MARK="$WORK/pwned-update-desc"
db_update "noa56s7x" -d "x; touch $MARK" >/dev/null 2>&1
assert_log_has "ARG:x; touch $MARK" "db_update 描述作为单参数传递"
assert_no_file "$MARK" "db_update 未执行注入命令"

reset_log
db_echo "a b" '$HOME' '`id`' '$(id)' >/dev/null 2>&1
assert_log_has "ARG:a b" "db_echo 保留空格参数"
assert_log_has 'ARG:$HOME' "db_echo 不做变量展开"
assert_log_has 'ARG:`id`' "db_echo 不做命令替换"
assert_log_has 'ARG:$(id)' "db_echo 不做子 shell 展开"

echo "== 4. 自动纠错（缺失必填 flag）在数组上工作 =="
reset_log
DB_TEST_FAIL_ONCE=1 db_show noa56s7x >/dev/null 2>&1
rc=$?
assert_rc "$rc" 0 "缺失必填 flag 后自动重试成功"
assert_log_has "ARG:--region" "重试时以独立参数追加 --region"
assert_log_has "ARG:cn-north-4" "重试时以独立参数追加猜测值"
assert_log_has "ARG:noa56s7x" "重试时保留原 tunnel ID 参数"

echo "== 5. 其他入口的 tunnel ID 校验 =="
reset_log
db_delete "bad id" >/dev/null 2>&1; assert_rc "$?" 1 "db_delete 拒绝非法 tunnel ID"
db_port_create "bad id" -p 22 >/dev/null 2>&1; assert_rc "$?" 1 "db_port_create 拒绝非法 tunnel ID"
db_port_delete "bad id" -p 22 >/dev/null 2>&1; assert_rc "$?" 1 "db_port_delete 拒绝非法 tunnel ID"
db_host "bad id" >/dev/null 2>&1; assert_rc "$?" 1 "db_host 拒绝非法 tunnel ID"

reset_log
db_port_create "noa56s7x" -p 22 --protocol auto >/dev/null 2>&1
assert_rc "$?" 0 "db_port_create 合法 ID 正常调用"
assert_log_has "ARG:--protocol" "db_port_create 传入 --protocol"
assert_log_has "ARG:auto" "db_port_create 传入 protocol 值"

echo
echo "结果: $PASSED 通过, $FAILED 失败"
[ "$FAILED" -eq 0 ]