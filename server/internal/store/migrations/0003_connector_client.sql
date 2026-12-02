-- 连接器记录 AI 客户端身份：MCP initialize 时客户端上报的 clientInfo.name / version（如 claude-code、cursor、codex）。
ALTER TABLE `xalfred_connectors` ADD COLUMN `client_name` VARCHAR(64) NULL, ADD COLUMN `client_version` VARCHAR(32) NULL;
