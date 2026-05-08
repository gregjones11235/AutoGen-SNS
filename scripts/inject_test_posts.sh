#!/bin/bash
# inject_test_posts.sh
# 向 ES 直接插入带过期时间的测试帖子，用于验证 controller 能查到并删除它们。
#
# 用法：
#   ./inject_test_posts.sh <ES_HOST> <ES_PORT> <ES_USER> <ES_PASS>
#
# 示例（本地 port-forward 后）：
#   ./inject_test_posts.sh localhost 9200 qwer 123ABc11qq

set -e

ES_HOST=${1:-localhost}
ES_PORT=${2:-9200}
ES_USER=${3:-qwer}
ES_PASS=${4:-123ABc11qq}
ES_URL="http://${ES_HOST}:${ES_PORT}"
AUTH="-u ${ES_USER}:${ES_PASS}"
INDEX="post"

# macOS 和 Linux 的 date 命令语法不同
minutes_ago() {
  local mins=$1
  if date --version >/dev/null 2>&1; then
    # Linux (GNU date)
    date -u -d "${mins} minutes ago" +%Y-%m-%dT%H:%M:%SZ
  else
    # macOS (BSD date)
    date -u -v-${mins}M +%Y-%m-%dT%H:%M:%SZ
  fi
}

echo "=================================================="
echo " Injecting test posts into ES: ${ES_URL}/${INDEX}"
echo "=================================================="

# ── Post 1: 10 分钟前（应被 maxAgeMinutes=3 的策略删除）───────────────────────
curl -s -X PUT "${ES_URL}/${INDEX}/_doc/test-post-001" \
  ${AUTH} \
  -H 'Content-Type: application/json' \
  -d "{
    \"id\":         \"test-post-001\",
    \"user\":       \"testuser\",
    \"message\":    \"Test post 1 - 10 minutes old, should be deleted\",
    \"url\":        \"https://fake-gcs.com/test-post-001\",
    \"type\":       \"image\",
    \"created_at\": \"$(minutes_ago 10)\"
  }" | python3 -m json.tool 2>/dev/null || echo "(raw response above)"

echo ""

# ── Post 2: 5 分钟前（应被 maxAgeMinutes=3 的策略删除）────────────────────────
curl -s -X PUT "${ES_URL}/${INDEX}/_doc/test-post-002" \
  ${AUTH} \
  -H 'Content-Type: application/json' \
  -d "{
    \"id\":         \"test-post-002\",
    \"user\":       \"testuser\",
    \"message\":    \"Test post 2 - 5 minutes old, should be deleted\",
    \"url\":        \"https://fake-gcs.com/test-post-002\",
    \"type\":       \"image\",
    \"created_at\": \"$(minutes_ago 5)\"
  }" | python3 -m json.tool 2>/dev/null || echo "(raw response above)"

echo ""

# ── Post 3: 1 分钟前（不应被 maxAgeMinutes=3 的策略删除）──────────────────────
curl -s -X PUT "${ES_URL}/${INDEX}/_doc/test-post-003" \
  ${AUTH} \
  -H 'Content-Type: application/json' \
  -d "{
    \"id\":         \"test-post-003\",
    \"user\":       \"testuser\",
    \"message\":    \"Test post 3 - 1 minute old, should NOT be deleted\",
    \"url\":        \"https://fake-gcs.com/test-post-003\",
    \"type\":       \"image\",
    \"created_at\": \"$(minutes_ago 1)\"
  }" | python3 -m json.tool 2>/dev/null || echo "(raw response above)"

echo ""
echo "=================================================="
echo " Verifying inserted posts..."
echo "=================================================="

curl -s -X GET "${ES_URL}/${INDEX}/_search?pretty" \
  ${AUTH} \
  -H 'Content-Type: application/json' \
  -d '{
    "query": {
      "terms": { "id": ["test-post-001", "test-post-002", "test-post-003"] }
    },
    "_source": ["id", "user", "message", "created_at"]
  }' | python3 -m json.tool 2>/dev/null

echo ""
echo "✅ Done. 3 posts injected:"
echo "   test-post-001: $(minutes_ago 10)  ← should be deleted by maxAgeMinutes=3"
echo "   test-post-002: $(minutes_ago 5)   ← should be deleted by maxAgeMinutes=3"
echo "   test-post-003: $(minutes_ago 1)   ← should NOT be deleted"
