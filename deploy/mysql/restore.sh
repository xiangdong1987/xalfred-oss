#!/bin/bash
# XAlfred MySQL 恢复脚本
# 从备份文件恢复数据库（用于灾难恢复或测试）
#
# 用法：
#   ./restore.sh /srv/xalfred-mysql/backups/daily/xalfred_20261110_030000.sql.gz
#   ./restore.sh /srv/xalfred-mysql/backups/weekly/xalfred_weekly_20261103_030000.sql.gz
#
# 注意：恢复前请确保：
#   1. 已停止 xalfred 应用（避免并发写入）
#   2. 确认备份文件完整性
#   3. 备份当前数据（以防恢复失败）

set -euo pipefail

# 检查参数
if [ $# -ne 1 ]; then
  echo "用法: $0 <backup_file.sql.gz>"
  echo "示例: $0 /srv/xalfred-mysql/backups/daily/xalfred_20261110_030000.sql.gz"
  exit 1
fi

BACKUP_FILE="$1"

if [ ! -f "${BACKUP_FILE}" ]; then
  echo "错误：备份文件不存在: ${BACKUP_FILE}"
  exit 1
fi

# 读取环境变量（从 .env 文件或环境）
if [ -f "$(dirname "$0")/.env" ]; then
  source "$(dirname "$0")/.env"
fi

MYSQL_HOST="${MYSQL_HOST:-xalfred-mysql}"
MYSQL_PORT="${MYSQL_PORT:-3306}"
MYSQL_USER="${MYSQL_USER:-root}"
MYSQL_PASSWORD="${MYSQL_ROOT_PASSWORD:-}"

if [ -z "${MYSQL_PASSWORD}" ]; then
  echo "错误：未设置 MYSQL_ROOT_PASSWORD（在 .env 或环境变量中）"
  exit 1
fi

echo "=========================================="
echo " XAlfred MySQL 数据恢复"
echo "=========================================="
echo "备份文件: ${BACKUP_FILE}"
echo "MySQL 主机: ${MYSQL_HOST}:${MYSQL_PORT}"
echo "恢复时间: $(date '+%Y-%m-%d %H:%M:%S %Z')"
echo "=========================================="
echo ""
echo "警告：此操作将覆盖当前数据库 xalfred 的所有数据！"
read -p "确认继续？(yes/no): " CONFIRM

if [ "${CONFIRM}" != "yes" ]; then
  echo "已取消恢复。"
  exit 0
fi

echo ""
echo "[$(date '+%Y-%m-%d %H:%M:%S')] 开始恢复..."

# 解压并导入（如果是 Docker 容器内运行，使用 docker exec）
if command -v docker &> /dev/null && docker ps --format '{{.Names}}' | grep -q '^xalfred-mysql$'; then
  echo "[$(date '+%Y-%m-%d %H:%M:%S')] 通过 Docker 容器恢复..."
  zcat "${BACKUP_FILE}" | docker exec -i xalfred-mysql \
    mysql -u "${MYSQL_USER}" -p"${MYSQL_PASSWORD}" 2>&1 | grep -v "mysql: \[Warning\]"
else
  # 直接连接（需要宿主机有 mysql 客户端且 MySQL 暴露端口）
  echo "[$(date '+%Y-%m-%d %H:%M:%S')] 通过 MySQL 客户端恢复..."
  zcat "${BACKUP_FILE}" | mysql \
    -h "${MYSQL_HOST}" \
    -P "${MYSQL_PORT}" \
    -u "${MYSQL_USER}" \
    -p"${MYSQL_PASSWORD}" 2>&1 | grep -v "mysql: \[Warning\]"
fi

echo "[$(date '+%Y-%m-%d %H:%M:%S')] 恢复完成！"
echo ""
echo "后续步骤："
echo "  1. 验证数据完整性（运行 verify-restore.sh 或手动检查表）"
echo "  2. 重启 xalfred 应用"
echo "  3. 测试应用功能"
