#!/bin/bash
# XAlfred MySQL 自动备份脚本
# 由 docker-compose.yml 的 backup 容器每日 3:00 UTC 执行
# 保留策略：7 个每日备份 + 4 个每周备份（周日）

set -euo pipefail

TIMESTAMP=$(date +%Y%m%d_%H%M%S)
WEEKDAY=$(date +%u)  # 1=Monday, 7=Sunday
BACKUP_DIR="/backups"
DAILY_DIR="${BACKUP_DIR}/daily"
WEEKLY_DIR="${BACKUP_DIR}/weekly"

# 创建备份目录
mkdir -p "${DAILY_DIR}" "${WEEKLY_DIR}"

# 每日备份文件名
DAILY_FILE="${DAILY_DIR}/xalfred_${TIMESTAMP}.sql.gz"

echo "[$(date '+%Y-%m-%d %H:%M:%S UTC')] Starting MySQL backup..."

# 先写临时文件，成功后再改名：失败时不留下看起来像备份的空 .gz
PARTIAL_FILE="${DAILY_FILE}.partial"
trap 'rm -f "${PARTIAL_FILE}"' EXIT

# 执行备份（--single-transaction 保证一致性快照，不锁表）
mysqldump \
  -h "${MYSQL_HOST}" \
  -P "${MYSQL_PORT}" \
  -u "${MYSQL_USER}" \
  -p"${MYSQL_PASSWORD}" \
  --single-transaction \
  --routines \
  --triggers \
  --events \
  --set-gtid-purged=OFF \
  --databases xalfred \
  | gzip > "${PARTIAL_FILE}"
mv "${PARTIAL_FILE}" "${DAILY_FILE}"

BACKUP_SIZE=$(du -h "${DAILY_FILE}" | cut -f1)
echo "[$(date '+%Y-%m-%d %H:%M:%S UTC')] Backup completed: ${DAILY_FILE} (${BACKUP_SIZE})"

# 如果今天是周日，复制到 weekly 目录
if [ "${WEEKDAY}" -eq 7 ]; then
  WEEKLY_FILE="${WEEKLY_DIR}/xalfred_weekly_${TIMESTAMP}.sql.gz"
  cp "${DAILY_FILE}" "${WEEKLY_FILE}"
  echo "[$(date '+%Y-%m-%d %H:%M:%S UTC')] Weekly backup saved: ${WEEKLY_FILE}"
fi

# 清理旧备份（保留最近 N 个）
RETENTION_DAYS=${BACKUP_RETENTION_DAYS:-7}
RETENTION_WEEKS=${BACKUP_RETENTION_WEEKS:-4}

echo "[$(date '+%Y-%m-%d %H:%M:%S UTC')] Cleaning old backups (daily: ${RETENTION_DAYS}, weekly: ${RETENTION_WEEKS})..."

# 删除超过 N 天的每日备份
find "${DAILY_DIR}" -name "xalfred_*.sql.gz" -type f -mtime +${RETENTION_DAYS} -delete

# 删除超过 N 周（N*7 天）的每周备份
WEEKLY_DAYS=$((RETENTION_WEEKS * 7))
find "${WEEKLY_DIR}" -name "xalfred_weekly_*.sql.gz" -type f -mtime +${WEEKLY_DAYS} -delete

echo "[$(date '+%Y-%m-%d %H:%M:%S UTC')] Backup retention cleanup completed."

# 可选：异地备份钩子（取消注释并配置远程目标）
# 示例：rsync 到远程服务器
# if [ -n "${REMOTE_BACKUP_HOST:-}" ]; then
#   echo "[$(date '+%Y-%m-%d %H:%M:%S UTC')] Syncing to remote: ${REMOTE_BACKUP_HOST}..."
#   rsync -avz --delete \
#     -e "ssh -i /root/.ssh/backup_key" \
#     "${BACKUP_DIR}/" \
#     "${REMOTE_BACKUP_HOST}:/path/to/remote/backups/xalfred/"
#   echo "[$(date '+%Y-%m-%d %H:%M:%S UTC')] Remote sync completed."
# fi

# 示例：上传到对象存储（AWS S3 / MinIO / Cloudflare R2）
# if [ -n "${S3_BUCKET:-}" ]; then
#   aws s3 cp "${DAILY_FILE}" "s3://${S3_BUCKET}/xalfred/daily/"
#   [ "${WEEKDAY}" -eq 7 ] && aws s3 cp "${WEEKLY_FILE}" "s3://${S3_BUCKET}/xalfred/weekly/"
# fi

echo "[$(date '+%Y-%m-%d %H:%M:%S UTC')] Backup job finished."
