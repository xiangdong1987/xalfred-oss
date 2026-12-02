#!/bin/bash
# XAlfred MySQL 恢复验证脚本
# 恢复后检查表结构和数据完整性
#
# 用法：
#   ./verify-restore.sh

set -euo pipefail

# 读取环境变量
if [ -f "$(dirname "$0")/.env" ]; then
  source "$(dirname "$0")/.env"
fi

MYSQL_HOST="${MYSQL_HOST:-xalfred-mysql}"
MYSQL_PORT="${MYSQL_PORT:-3306}"
MYSQL_USER="${MYSQL_USER:-root}"
MYSQL_PASSWORD="${MYSQL_ROOT_PASSWORD:-}"

if [ -z "${MYSQL_PASSWORD}" ]; then
  echo "错误：未设置 MYSQL_ROOT_PASSWORD"
  exit 1
fi

MYSQL_CMD="mysql -h ${MYSQL_HOST} -P ${MYSQL_PORT} -u ${MYSQL_USER} -p${MYSQL_PASSWORD} -N -B"

echo "=========================================="
echo " XAlfred MySQL 恢复验证"
echo "=========================================="
echo ""

# 检查数据库是否存在
if ! echo "SELECT 1 FROM information_schema.schemata WHERE schema_name='xalfred'" | ${MYSQL_CMD} | grep -q 1; then
  echo "❌ 错误：数据库 xalfred 不存在"
  exit 1
fi
echo "✅ 数据库 xalfred 存在"

# 检查必需的表
REQUIRED_TABLES=(
  "xalfred_users"
  "xalfred_identities"
  "xalfred_connectors"
  "xalfred_inbox_requests"
  "xalfred_push_devices"
  "xalfred_schema_migrations"
)

echo ""
echo "检查表结构..."
for table in "${REQUIRED_TABLES[@]}"; do
  if echo "SELECT 1 FROM information_schema.tables WHERE table_schema='xalfred' AND table_name='${table}'" | ${MYSQL_CMD} | grep -q 1; then
    ROW_COUNT=$(echo "SELECT COUNT(*) FROM xalfred.${table}" | ${MYSQL_CMD})
    echo "  ✅ ${table} (${ROW_COUNT} rows)"
  else
    echo "  ❌ ${table} 不存在"
    exit 1
  fi
done

# 检查字符集
echo ""
echo "检查字符集配置..."
CHARSET=$(echo "SELECT default_character_set_name FROM information_schema.schemata WHERE schema_name='xalfred'" | ${MYSQL_CMD})
COLLATION=$(echo "SELECT default_collation_name FROM information_schema.schemata WHERE schema_name='xalfred'" | ${MYSQL_CMD})

if [ "${CHARSET}" = "utf8mb4" ] && [ "${COLLATION}" = "utf8mb4_unicode_ci" ]; then
  echo "  ✅ 字符集: ${CHARSET}, 排序规则: ${COLLATION}"
else
  echo "  ⚠️  字符集: ${CHARSET}, 排序规则: ${COLLATION}（期望 utf8mb4 / utf8mb4_unicode_ci）"
fi

# 检查索引完整性（示例：检查关键索引是否存在）
echo ""
echo "检查索引..."
INDEXES=(
  "xalfred_identities:xalfred_identities_provider_subject"
  "xalfred_connectors:xalfred_connectors_token_hash"
  "xalfred_push_devices:xalfred_push_devices_token"
)

for idx in "${INDEXES[@]}"; do
  TABLE="${idx%%:*}"
  INDEX="${idx#*:}"
  if echo "SELECT 1 FROM information_schema.statistics WHERE table_schema='xalfred' AND table_name='${TABLE}' AND index_name='${INDEX}'" | ${MYSQL_CMD} | grep -q 1; then
    echo "  ✅ ${TABLE}.${INDEX}"
  else
    echo "  ❌ ${TABLE}.${INDEX} 缺失"
  fi
done

# 数据完整性检查（CHECKSUM TABLE）
echo ""
echo "计算表校验和（CHECKSUM TABLE）..."
CHECKSUM_OUTPUT=$(echo "CHECKSUM TABLE $(printf 'xalfred.%s,' "${REQUIRED_TABLES[@]}" | sed 's/,$//')" | ${MYSQL_CMD})
echo "${CHECKSUM_OUTPUT}" | while read -r line; do
  echo "  ${line}"
done

echo ""
echo "=========================================="
echo " 验证完成"
echo "=========================================="
echo ""
echo "后续步骤："
echo "  1. 对比恢复前的表校验和（如有记录）"
echo "  2. 重启 xalfred 应用并测试功能"
echo "  3. 检查应用日志确认无异常"
