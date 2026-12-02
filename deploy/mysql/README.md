# XAlfred MySQL - 本地数据库部署

在应用同机用 Docker 跑 MySQL 8，附自动备份与恢复脚本。应用容器通过 Docker 网络 `xalfred-network` 访问它，不对外暴露端口。

## 目录

- [部署步骤](#部署步骤)
- [备份与恢复](#备份与恢复)
- [维护](#维护)
- [故障排查](#故障排查)

---

## 部署步骤

### 1. 准备环境变量

```bash
cd /path/to/xalfred/deploy/mysql
cp .env.example .env
nano .env  # 填写强密码
```

`.env` 内容示例：

```bash
MYSQL_ROOT_PASSWORD=your-strong-root-password-here
XALFRED_PASSWORD=your-strong-xalfred-password-here
```

### 2. 创建宿主机目录

```bash
sudo mkdir -p /srv/xalfred-mysql/data /srv/xalfred-mysql/backups
sudo chown -R 999:999 /srv/xalfred-mysql/data  # MySQL 容器用户 UID=999
```

### 3. 启动 MySQL

```bash
docker compose up -d
docker compose logs -f mysql  # 查看启动日志，等待 "ready for connections"
```

健康检查：

```bash
docker compose ps  # mysql 和 backup 应为 healthy / running
docker exec -it xalfred-mysql mysql -uroot -p -e "SELECT VERSION();"
```

## 备份与恢复

### 自动备份

- **执行时间**：每日 3:00 UTC
- **保留策略**：7 个每日备份 + 4 个每周备份（周日）
- **位置**：`/srv/xalfred-mysql/backups/daily/` 和 `weekly/`

查看备份日志：

```bash
docker logs xalfred-mysql-backup
```

### 手动备份

```bash
docker exec xalfred-mysql mysqldump \
  -uroot -p"$(grep MYSQL_ROOT_PASSWORD .env | cut -d= -f2)" \
  --single-transaction --routines --triggers --databases xalfred \
  | gzip > /srv/xalfred-mysql/backups/manual/xalfred_$(date +%Y%m%d_%H%M%S).sql.gz
```

### 恢复数据

```bash
cd /path/to/xalfred/deploy/mysql

# 1. 停止应用（防止并发写入）
# docker stop xalfred（或在你的编排工具里停掉应用）

# 2. 恢复备份
./restore.sh /srv/xalfred-mysql/backups/daily/xalfred_20261110_030000.sql.gz

# 3. 验证恢复
./verify-restore.sh

# 4. 重启应用
# docker start xalfred
```

### 异地备份（可选）

编辑 `backup.sh`，取消注释并配置：

**方案 A：rsync 到远程服务器**

```bash
REMOTE_BACKUP_HOST="user@backup-server:/path/to/backups/xalfred/"
```

**方案 B：上传到对象存储（S3 / R2）**

```bash
S3_BUCKET="my-backup-bucket"
# 需在 docker-compose.yml 的 backup 容器添加 AWS CLI 和凭据
```

---

## 维护

### 查看容器状态

```bash
cd /path/to/xalfred/deploy/mysql
docker compose ps
docker compose logs -f mysql
```

### 连接数据库

```bash
docker exec -it xalfred-mysql mysql -uroot -p
```

### 监控磁盘空间

```bash
du -sh /srv/xalfred-mysql/data
du -sh /srv/xalfred-mysql/backups
```

### 慢查询日志

```bash
docker exec -it xalfred-mysql tail -f /var/lib/mysql/slow.log
```

### 清理旧备份（手动）

```bash
find /srv/xalfred-mysql/backups/daily/ -name "*.sql.gz" -mtime +30 -delete
```

---

## 故障排查

### MySQL 无法启动

检查日志：

```bash
docker compose logs mysql
docker exec xalfred-mysql cat /var/log/mysql/error.log
```

常见原因：

1. **权限问题**：`sudo chown -R 999:999 /srv/xalfred-mysql/data`
2. **磁盘空间不足**：`df -h`
3. **配置错误**：检查 `my.cnf` 语法

### 应用无法连接 MySQL

1. **检查网络**：

   ```bash
   docker exec xalfred ping xalfred-mysql
   docker network inspect xalfred-network
   ```

2. **检查 DSN**：确认 `XALFRED_DSN` 中密码、主机名、数据库名正确

3. **检查用户权限**：

   ```sql
   docker exec -it xalfred-mysql mysql -uroot -p
   SHOW GRANTS FOR 'xalfred'@'%';
   -- 应有 ALL PRIVILEGES ON `xalfred`.*（应用启动时自动建表/加列/加索引，需要 DDL 权限）
   ```

### 备份失败

查看 backup 容器日志：

```bash
docker compose logs backup
```

常见原因：

1. **调度没在跑**：`docker logs xalfred-mysql-backup` 应能看到 `next backup at …`；没有就 `docker compose up -d backup`
2. **权限问题**：`/srv/xalfred-mysql/backups` 应可写
3. **磁盘空间不足**


## 配置文件说明

| 文件 | 说明 |
|------|------|
| `docker-compose.yml` | MySQL + backup 容器定义 |
| `.env` | 数据库密码（勿提交 Git） |
| `.env.example` | 环境变量模板 |
| `my.cnf` | MySQL 配置（字符集、连接数、性能） |
| `backup.sh` | 自动备份脚本 |
| `restore.sh` | 恢复脚本 |
| `verify-restore.sh` | 恢复验证脚本 |

---

## 版本信息

- **MySQL**: 8.0.40 (LTS, 支持到 2026-04)
- **字符集**: utf8mb4 / utf8mb4_unicode_ci
- **端口**: 内部 3306（不对外暴露）
- **数据卷**: `/srv/xalfred-mysql/data`
- **备份目录**: `/srv/xalfred-mysql/backups`
