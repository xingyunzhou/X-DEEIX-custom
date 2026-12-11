package conversation

import (
	"context"

	domainconversation "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/domain/conversation"
	model "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/infra/persistence/models"
	"gorm.io/gorm"
)

// ResetAssistantMessageForRetry 就地重置一条失败的助手消息，供重试重新生成。
// 消息 ID/公开 ID/父节点保持不变，因此其后的消息仍然保留在同一条分支上。
func (r *Repo) ResetAssistantMessageForRetry(ctx context.Context, item *domainconversation.Message) error {
	if item == nil || item.ID == 0 {
		return gorm.ErrRecordNotFound
	}
	return translateError(r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("message_id = ?", item.ID).Delete(&model.ChatRunEvent{}).Error; err != nil {
			return err
		}
		if err := tx.Where("message_id = ?", item.ID).Delete(&model.ChatContextRecord{}).Error; err != nil {
			return err
		}
		if err := tx.Where("message_id = ?", item.ID).Delete(&model.MessageChunk{}).Error; err != nil {
			return err
		}
		if err := tx.Where("message_id = ?", item.ID).Delete(&model.Attachment{}).Error; err != nil {
			return err
		}
		result := tx.Model(&model.Message{}).
			Where("id = ? AND user_id = ? AND role = ?", item.ID, item.UserID, "assistant").
			Updates(map[string]interface{}{
				"run_id":                     item.RunID,
				"content":                    "",
				"reasoning_content":          "",
				"branch_reason":              item.BranchReason,
				"status":                     item.Status,
				"error_code":                 item.ErrorCode,
				"error_message":              item.ErrorMessage,
				"token_usage":                0,
				"input_tokens":               0,
				"output_tokens":              0,
				"cache_read_tokens":          0,
				"cache_write_tokens":         0,
				"reasoning_tokens":           0,
				"latency_ms":                 0,
				"billed_currency":            "USD",
				"billed_nanousd":             0,
				"pricing_snapshot":           "",
				"knowledge_sources_json":     "[]",
				"moderation_event_id":        "",
				"moderation_categories_json": "[]",
				"attachments":                "[]",
			})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		return nil
	}))
}
