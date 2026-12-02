-- XAlfred 初始表。全部 xalfred_ 前缀、不建外键，可与其他应用共库，也可整组迁走。
CREATE TABLE IF NOT EXISTS `xalfred_users` (
  `id` VARCHAR(26) NOT NULL,
  `display_name` VARCHAR(191) NOT NULL DEFAULT '',
  `email` VARCHAR(191) NULL,
  `created_at` DATETIME(3) NOT NULL,
  `last_login_at` DATETIME(3) NOT NULL,
  PRIMARY KEY (`id`)
) DEFAULT CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `xalfred_identities` (
  `id` VARCHAR(26) NOT NULL,
  `user_id` VARCHAR(26) NOT NULL,
  `provider` VARCHAR(16) NOT NULL,
  `subject` VARCHAR(191) NOT NULL,
  `email` VARCHAR(191) NULL,
  `created_at` DATETIME(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE INDEX `xalfred_identities_provider_subject` (`provider`, `subject`),
  INDEX `xalfred_identities_user` (`user_id`)
) DEFAULT CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `xalfred_connectors` (
  `id` VARCHAR(26) NOT NULL,
  `user_id` VARCHAR(26) NOT NULL,
  `name` VARCHAR(191) NOT NULL,
  `token_hash` CHAR(64) NOT NULL,
  `created_at` DATETIME(3) NOT NULL,
  `last_used_at` DATETIME(3) NULL,
  `revoked_at` DATETIME(3) NULL,
  PRIMARY KEY (`id`),
  UNIQUE INDEX `xalfred_connectors_token_hash` (`token_hash`),
  INDEX `xalfred_connectors_user` (`user_id`)
) DEFAULT CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `xalfred_inbox_requests` (
  `id` VARCHAR(26) NOT NULL,
  `user_id` VARCHAR(26) NOT NULL,
  `connector_id` VARCHAR(26) NOT NULL,
  `kind` VARCHAR(16) NOT NULL,
  `title` VARCHAR(191) NOT NULL,
  `body` TEXT NULL,
  `options` TEXT NULL,
  `action` TEXT NULL,
  `status` VARCHAR(16) NOT NULL,
  `answer` TEXT NULL,
  `created_at` DATETIME(3) NOT NULL,
  `answered_at` DATETIME(3) NULL,
  `expires_at` DATETIME(3) NOT NULL,
  PRIMARY KEY (`id`),
  INDEX `xalfred_inbox_user_status` (`user_id`, `status`, `expires_at`),
  INDEX `xalfred_inbox_user_created` (`user_id`, `created_at`),
  INDEX `xalfred_inbox_connector_created` (`connector_id`, `created_at`)
) DEFAULT CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `xalfred_push_devices` (
  `id` VARCHAR(26) NOT NULL,
  `user_id` VARCHAR(26) NOT NULL,
  `token` VARCHAR(191) NOT NULL,
  `environment` VARCHAR(16) NOT NULL,
  `created_at` DATETIME(3) NOT NULL,
  `last_seen_at` DATETIME(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE INDEX `xalfred_push_devices_token` (`token`),
  INDEX `xalfred_push_devices_user` (`user_id`)
) DEFAULT CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
