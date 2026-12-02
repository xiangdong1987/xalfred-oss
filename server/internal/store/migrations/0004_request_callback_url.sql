-- 请求可带回调地址：本人回答后服务端 POST 一次结果（给没有 shell 的自建 Bot / Grok 用，免轮询）。
ALTER TABLE `xalfred_inbox_requests` ADD COLUMN `callback_url` VARCHAR(500) NULL;
