-- 创建方可撤回待回答的请求：status 新增取值 cancelled（VARCHAR(16) 够用），另记撤回时间和原因。
ALTER TABLE `xalfred_inbox_requests` ADD COLUMN `cancelled_at` DATETIME(3) NULL, ADD COLUMN `cancel_reason` VARCHAR(255) NULL;
