-- 管理员账号表（配置式管理，不支持在线注册）
CREATE TABLE IF NOT EXISTS `xalfred_admin_accounts` (
  `id` VARCHAR(26) NOT NULL,
  `username` VARCHAR(64) NOT NULL,
  `password_hash` VARCHAR(191) NOT NULL,
  `created_at` DATETIME(3) NOT NULL,
  `last_login_at` DATETIME(3) NULL,
  `enabled` BOOLEAN NOT NULL DEFAULT TRUE,
  PRIMARY KEY (`id`),
  UNIQUE INDEX `xalfred_admin_accounts_username` (`username`)
) DEFAULT CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;

-- 管理员会话表（JWT 签发记录，支持主动撤销）
CREATE TABLE IF NOT EXISTS `xalfred_admin_sessions` (
  `id` VARCHAR(26) NOT NULL,
  `admin_id` VARCHAR(26) NOT NULL,
  `token_hash` CHAR(64) NOT NULL,
  `created_at` DATETIME(3) NOT NULL,
  `expires_at` DATETIME(3) NOT NULL,
  `revoked_at` DATETIME(3) NULL,
  PRIMARY KEY (`id`),
  UNIQUE INDEX `xalfred_admin_sessions_token_hash` (`token_hash`),
  INDEX `xalfred_admin_sessions_admin` (`admin_id`),
  INDEX `xalfred_admin_sessions_expires` (`expires_at`)
) DEFAULT CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;

-- 管理员操作日志
CREATE TABLE IF NOT EXISTS `xalfred_admin_logs` (
  `id` VARCHAR(26) NOT NULL,
  `admin_id` VARCHAR(26) NOT NULL,
  `action` VARCHAR(64) NOT NULL,
  `target_type` VARCHAR(32) NULL,
  `target_id` VARCHAR(26) NULL,
  `details` TEXT NULL,
  `ip_address` VARCHAR(45) NULL,
  `created_at` DATETIME(3) NOT NULL,
  PRIMARY KEY (`id`),
  INDEX `xalfred_admin_logs_admin_created` (`admin_id`, `created_at`),
  INDEX `xalfred_admin_logs_target` (`target_type`, `target_id`)
) DEFAULT CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;

-- 用户订阅计划表（Free / Pro / Enterprise 等）
CREATE TABLE IF NOT EXISTS `xalfred_user_plans` (
  `id` VARCHAR(26) NOT NULL,
  `user_id` VARCHAR(26) NOT NULL,
  `plan_type` VARCHAR(32) NOT NULL DEFAULT 'free',
  `granted_by` VARCHAR(26) NULL,
  `granted_at` DATETIME(3) NOT NULL,
  `expires_at` DATETIME(3) NULL,
  `storekit_transaction_id` VARCHAR(191) NULL,
  `storekit_original_transaction_id` VARCHAR(191) NULL,
  `notes` TEXT NULL,
  PRIMARY KEY (`id`),
  INDEX `xalfred_user_plans_user` (`user_id`),
  INDEX `xalfred_user_plans_expires` (`expires_at`),
  INDEX `xalfred_user_plans_storekit_orig` (`storekit_original_transaction_id`)
) DEFAULT CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;

-- 用户配额配置表（覆盖全局默认值）
CREATE TABLE IF NOT EXISTS `xalfred_user_quotas` (
  `user_id` VARCHAR(26) NOT NULL,
  `max_connectors` INT NULL,
  `monthly_requests` INT NULL,
  `notes` TEXT NULL,
  `updated_at` DATETIME(3) NOT NULL,
  PRIMARY KEY (`user_id`)
) DEFAULT CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;

-- 全局配额配置表（单行配置）
CREATE TABLE IF NOT EXISTS `xalfred_global_config` (
  `key` VARCHAR(64) NOT NULL,
  `value` TEXT NOT NULL,
  `updated_at` DATETIME(3) NOT NULL,
  PRIMARY KEY (`key`)
) DEFAULT CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;

-- 给 xalfred_inbox_requests 添加索引以支持统计查询
-- MySQL 8 不支持 CREATE INDEX IF NOT EXISTS（那是 MariaDB 语法）；重跑时「索引已存在」由 Migrate 当作已完成跳过。
CREATE INDEX `xalfred_inbox_created_kind_status` ON `xalfred_inbox_requests` (`created_at`, `kind`, `status`);
CREATE INDEX `xalfred_inbox_user_created_kind` ON `xalfred_inbox_requests` (`user_id`, `created_at`, `kind`);
