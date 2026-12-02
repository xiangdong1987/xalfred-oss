-- 付费订阅与配额追踪表

-- 用户订阅表：记录用户的订阅计划和状态
CREATE TABLE IF NOT EXISTS `xalfred_subscriptions` (
  `id` VARCHAR(26) NOT NULL,
  `user_id` VARCHAR(26) NOT NULL,
  `plan` VARCHAR(16) NOT NULL DEFAULT 'free', -- free | pro
  `status` VARCHAR(16) NOT NULL DEFAULT 'active', -- active | expired | cancelled
  `original_transaction_id` VARCHAR(191) NULL, -- App Store 原始交易 ID（续订时不变）
  `product_id` VARCHAR(191) NULL, -- com.xfuteam.alfred.pro.monthly / .yearly
  `expires_at` DATETIME(3) NULL, -- Pro 过期时间；free 为 NULL
  `auto_renewing` BOOLEAN NULL, -- 是否自动续订
  `environment` VARCHAR(16) NULL, -- production | sandbox
  `created_at` DATETIME(3) NOT NULL,
  `updated_at` DATETIME(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE INDEX `xalfred_subscriptions_user` (`user_id`),
  INDEX `xalfred_subscriptions_original_tx` (`original_transaction_id`)
) DEFAULT CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;

-- App Store 交易记录表：存储验证过的 App Store Server Notification 和交易 JWS
CREATE TABLE IF NOT EXISTS `xalfred_appstore_transactions` (
  `id` VARCHAR(26) NOT NULL,
  `user_id` VARCHAR(26) NOT NULL,
  `original_transaction_id` VARCHAR(191) NOT NULL,
  `transaction_id` VARCHAR(191) NOT NULL, -- 每次续订不同
  `product_id` VARCHAR(191) NOT NULL,
  `purchase_date` DATETIME(3) NOT NULL,
  `expires_date` DATETIME(3) NULL,
  `environment` VARCHAR(16) NOT NULL, -- production | sandbox
  `notification_type` VARCHAR(64) NULL, -- SUBSCRIBED | DID_RENEW | EXPIRED 等
  `subtype` VARCHAR(64) NULL,
  `received_at` DATETIME(3) NOT NULL,
  PRIMARY KEY (`id`),
  INDEX `xalfred_appstore_tx_user` (`user_id`),
  INDEX `xalfred_appstore_tx_original` (`original_transaction_id`),
  UNIQUE INDEX `xalfred_appstore_tx_txid` (`transaction_id`)
) DEFAULT CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;

-- 每月决策配额使用记录表：按用户 + 月份聚合
CREATE TABLE IF NOT EXISTS `xalfred_monthly_usage` (
  `id` VARCHAR(26) NOT NULL,
  `user_id` VARCHAR(26) NOT NULL,
  `year_month` INT NOT NULL, -- YYYYMM，如 202611
  `decision_count` INT NOT NULL DEFAULT 0, -- ask / choose / approve 计数，不含 notify
  `created_at` DATETIME(3) NOT NULL,
  `updated_at` DATETIME(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE INDEX `xalfred_monthly_usage_user_month` (`user_id`, `year_month`)
) DEFAULT CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
