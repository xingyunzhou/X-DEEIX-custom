-- WARNING: 不可逆清理脚本；仅作迁移说明，启动时由 schema.Migrate() 自动执行等价删除。
-- 迁移脚本：删除已下线的「制品」与「文档卡片」功能表
-- 创建时间：2026-12-02
-- 背景：「制品」与「文档卡片」两项功能已从产品中移除，相关数据不再被任何代码读取。
--       本脚本删除其专属表，包含全部历史数据，执行后不可恢复。
--       上下文证据表 chat_context_records、媒体/工具产物不受影响。
-- 可重复执行（IF EXISTS）。

-- 先删分享表，再删制品表与卡片表。
DROP TABLE IF EXISTS chat_artifact_shares;
DROP TABLE IF EXISTS chat_artifacts;
DROP TABLE IF EXISTS chat_doc_cards;

-- 回滚说明：被删除的数据只能从备份恢复，无法通过脚本重建。
