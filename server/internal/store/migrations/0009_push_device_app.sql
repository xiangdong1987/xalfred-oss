-- 推送设备区分 App：which app a device belongs to；默认 alfred（老设备都是）。
-- APNs token 按 App 区分，token 唯一索引保持不变。
ALTER TABLE `xalfred_push_devices` ADD COLUMN `app` VARCHAR(16) NOT NULL DEFAULT 'alfred';
