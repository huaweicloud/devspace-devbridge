#!/bin/bash
# setup-devbridge-ssh.sh 解析与安全约束回归测试（Issue #46）
#
# 覆盖：
#   1. Tunnel ID 解析在英文/中文输出下都可用，且拒绝非法值；
#   2. 脚本固定 DEVBRIDGE_LANG=en；
#   3. 不再使用 pkill -f 误杀全部 host；
#   4. API Key 通过 HW_API_KEY 环境变量传给 CLI（并保留旧 CLI 回退）。
#
# 用法: bash setup/tests/setup_parse_test.sh
set -o pipefail

TEST_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
SCRIPT="$(cd "$TEST_DIR/.." && pwd)/setup-devbridge-ssh.sh"

PASSED=0
FAILED=0
pass() { echo "ok   - $1"; PASSED=$((PASSED + 1)); }
fail() { echo "FAIL - $1"; FAILED=$((FAILED + 1)); }

# 从 setup 脚本中抽出 extract_tunnel_id 函数（首个定义）用于直接测试
func_src=$(awk '/^extract_tunnel_id\(\) \{/ { f = 1 } f { print } f && /^\}/ { exit }' "$SCRIPT")
if [ -z "$func_src" ]; then
    echo "FAIL - 未在 $SCRIPT 中找到 extract_tunnel_id 定义"
    exit 1
fi
# shellcheck disable=SC1090,SC2086
eval "$func_src"

echo "== 1. Tunnel ID 解析 =="
case_expect() {
    local input="$1" want="$2" desc="$3" got
    got=$(extract_tunnel_id "$input")
    if [ "$got" = "$want" ]; then pass "$desc"; else fail "$desc（得到 '$got'，期望 '$want'）"; fi
}

case_expect "Tunnel ID:            noa56s7x" "noa56s7x" "英文输出解析"
case_expect "Tunnel ID:	noa56s7x" "noa56s7x" "英文输出（tab 分隔）解析"
case_expect "隧道ID:      noa56s7x" "noa56s7x" "中文输出解析"
case_expect "Tunnel ID:            noa56s7x
Tunnel URL: https://noa56s7x.cn-north-4-bridge.myhuaweicloud.com" "noa56s7x" "多行输出只取 ID"
case_expect "Tunnel ID:  abc12345; touch /tmp/pwned" "" "拒绝含命令注入的 ID"
case_expect "Tunnel ID:  abc12" "" "拒绝长度不符的 ID"
case_expect "创建失败: quota exceeded" "" "无 ID 时返回空串"

echo "== 2. 脚本安全约束 =="
if grep -q 'export DEVBRIDGE_LANG=en' "$SCRIPT"; then
    pass "固定 DEVBRIDGE_LANG=en"
else
    fail "未固定 DEVBRIDGE_LANG=en"
fi

if grep -qE '^[[:space:]]*pkill -f "devbridge host"' "$SCRIPT"; then
    fail "仍存在 pkill -f \"devbridge host\" 误杀"
else
    pass "不再 pkill -f 全部 host"
fi

if grep -q 'HW_API_KEY="\$key"' "$SCRIPT"; then
    pass "登录通过 HW_API_KEY 环境变量传密钥"
else
    fail "未通过 HW_API_KEY 环境变量传密钥"
fi

if grep -q 'auth login --api-key "\$key"' "$SCRIPT"; then
    pass "保留旧 CLI 的 --api-key 回退路径（仅探测失败时使用）"
else
    fail "缺少旧 CLI 回退路径"
fi

if grep -q 'systemctl stop "\$SERVICE_NAME"' "$SCRIPT"; then
    pass "systemd 场景仅停止自身服务"
else
    fail "缺少 systemctl stop 自身服务"
fi

if grep -q 'PID_FILE' "$SCRIPT"; then
    pass "无 systemd 场景使用 PID 文件"
else
    fail "缺少 PID 文件兜底"
fi

echo
echo "结果: $PASSED 通过, $FAILED 失败"
[ "$FAILED" -eq 0 ]