package skill

import "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/shared/apperr"

// 由 transport 层直接判定的请求错误（路径参数、必填校验、运行时依赖缺失等）。
// 错误码与文案是前端依赖的 API 契约，改动需同步 apps/web/i18n/messages/*/errors.json。
var (
	errInvalidSkillID        = apperr.New("skill.invalid_id", "invalid skill id")
	errInvalidGitHubURL      = apperr.New("skill.github_invalid_url", "invalid GitHub repository URL")
	errGitHubFetchFailed     = apperr.New("skill.github_fetch_failed", "failed to fetch GitHub repository")
	errGitHubPackageTooLarge = apperr.New("skill.github_package_too_large", "GitHub skill package is too large")
	errGitHubPackageInvalid  = apperr.New("skill.github_package_invalid", "GitHub repository does not contain a valid skill package")
)
