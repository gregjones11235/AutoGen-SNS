#!/bin/bash
# verify_posts.sh
# 在 controller 运行后验证测试帖子是否被正确删除。

ES_HOST=${1:-localhost}
ES_PORT=${2:-9200}
ES_USER=${3:-qwer}
ES_PASS=${4:-123ABc11qq}
ES_URL="http://${ES_HOST}:${ES_PORT}"
AUTH="-u ${ES_USER}:${ES_PASS}"

echo "=================================================="
echo " Checking test posts after controller cleanup..."
echo "=================================================="

RESULT=$(curl -s -X GET "${ES_URL}/post/_search" \
  ${AUTH} \
  -H 'Content-Type: application/json' \
  -d '{
    "query": {
      "terms": { "id": ["test-post-001", "test-post-002", "test-post-003"] }
    },
    "_source": ["id", "message", "created_at"]
  }')

echo "$RESULT" | python3 -m json.tool 2>/dev/null || echo "$RESULT"

# 简单判断
HITS=$(echo "$RESULT" | python3 -c "import sys,json; d=json.load(sys.stdin); print(d['hits']['total']['value'])" 2>/dev/null)
echo ""
echo "Remaining test posts: ${HITS}"

if [ "$HITS" = "1" ]; then
  echo "✅ PASS: test-post-001 and test-post-002 deleted, test-post-003 survived"
elif [ "$HITS" = "0" ]; then
  echo "⚠️  All 3 deleted (check if test-post-003 was also expired by the time controller ran)"
elif [ "$HITS" = "3" ]; then
  echo "❌ FAIL: Controller has not run yet, or cleanup did not work"
else
  echo "ℹ️  ${HITS} posts remain"
fi
