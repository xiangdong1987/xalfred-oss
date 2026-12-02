-- 推送设备分两类：alert = iPhone 可操作通知；widget = 手表表盘复杂功能（WidgetKit 推送刷新，watchOS 26+）。
ALTER TABLE `xalfred_push_devices` ADD COLUMN `kind` VARCHAR(16) NOT NULL DEFAULT 'alert';
