package skill

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"strings"
	"time"

	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/shared/response"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/transport/http/middleware"
	"github.com/gin-gonic/gin"
)

const (
	// maxGitHubPackageBytes 限制 GitHub 仓库 zip 下载大小（与应用层技能包上限一致）。
	maxGitHubPackageBytes = 10 << 20
	// maxGitHubPackageUncompressedBytes 限制重新打包后的解压总大小。
	maxGitHubPackageUncompressedBytes = 20 << 20
	// maxGitHubPackageFiles 限制重新打包后的文件数量。
	maxGitHubPackageFiles = 200
	// gitHubFetchTimeout 限制远端仓库下载时间。
	gitHubFetchTimeout = 30 * time.Second
)

// GitHubImportRequest 描述 GitHub 技能包导入请求。
type GitHubImportRequest struct {
	URL string `json:"url" binding:"required"`
}

// ImportMySkillFromGitHub godoc
// @Summary 从 GitHub 仓库导入我的技能包
// @Description 根据 GitHub 仓库（或仓库子目录）地址下载 zip 并导入为用户自定义包技能
// @Tags skills
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param body body GitHubImportRequest true "GitHub 仓库地址"
// @Success 200 {object} SkillResponseDoc
// @Failure 400 {object} ErrorDoc
// @Failure 409 {object} ErrorDoc
// @Failure 500 {object} ErrorDoc
// @Router /skills/mine/import/github [post]
func (h *Handler) ImportMySkillFromGitHub(c *gin.Context) {
	var req GitHubImportRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ErrorFrom(c, http.StatusBadRequest, errInvalidGitHubURL)
		return
	}
	owner, repo, ref, subdir, err := parseGitHubSkillURL(req.URL)
	if err != nil {
		response.ErrorFrom(c, http.StatusBadRequest, errInvalidGitHubURL)
		return
	}

	zipData, err := downloadGitHubZip(c.Request.Context(), owner, repo, ref)
	if err != nil {
		response.ErrorFrom(c, http.StatusBadRequest, errGitHubFetchFailed)
		return
	}
	if subdir != "" {
		zipData, err = filterGitHubSubdir(zipData, subdir)
		if err != nil {
			if errors.Is(err, errGitHubPackageTooLarge) {
				response.ErrorFrom(c, http.StatusBadRequest, errGitHubPackageTooLarge)
				return
			}
			response.ErrorFrom(c, http.StatusBadRequest, errGitHubPackageInvalid)
			return
		}
	}

	userID := middleware.MustUserID(c)
	item, err := h.service.ImportUserPackage(c.Request.Context(), userID, zipData)
	if err != nil {
		writeSkillError(c, err)
		return
	}
	h.service.RecordAudit(c.Request.Context(), auditInput(c, "skill.import_github_package", item.ID, map[string]interface{}{
		"trigger": item.Trigger,
		"files":   len(item.PackageFiles),
		"repo":    owner + "/" + repo,
		"ref":     ref,
		"subdir":  subdir,
	}))
	response.Success(c, SkillDataResponse{Skill: toSkillResponse(*item)})
}

// parseGitHubSkillURL 解析 GitHub 仓库地址，支持 /owner/repo、/owner/repo/tree/<ref> 及子目录。
func parseGitHubSkillURL(raw string) (owner string, repo string, ref string, subdir string, err error) {
	value := strings.TrimSpace(raw)
	if value != "" && !strings.Contains(value, "://") {
		value = "https://" + value
	}
	parsed, parseErr := url.Parse(value)
	if parseErr != nil || parsed.Hostname() == "" {
		return "", "", "", "", fmt.Errorf("invalid github url")
	}
	if parsed.Scheme != "https" && parsed.Scheme != "http" {
		return "", "", "", "", fmt.Errorf("invalid github url scheme")
	}
	host := strings.ToLower(parsed.Hostname())
	if host != "github.com" && host != "www.github.com" {
		return "", "", "", "", fmt.Errorf("unsupported github host")
	}
	parts := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	if len(parts) < 2 {
		return "", "", "", "", fmt.Errorf("invalid github repository path")
	}
	owner = strings.TrimSpace(parts[0])
	repo = strings.TrimSuffix(strings.TrimSpace(parts[1]), ".git")
	if owner == "" || repo == "" {
		return "", "", "", "", fmt.Errorf("invalid github repository path")
	}
	if len(parts) > 2 {
		if parts[2] != "tree" || len(parts) < 4 {
			return "", "", "", "", fmt.Errorf("unsupported github path")
		}
		ref = strings.TrimSpace(parts[3])
		if len(parts) > 4 {
			subdir = strings.Trim(strings.Join(parts[4:], "/"), "/")
		}
	}
	return owner, repo, ref, subdir, nil
}

// downloadGitHubZip 下载 GitHub 仓库 zip；未指定 ref 时使用默认分支（HEAD）。
func downloadGitHubZip(ctx context.Context, owner string, repo string, ref string) ([]byte, error) {
	zipURL := fmt.Sprintf("https://codeload.github.com/%s/%s/zip/HEAD", url.PathEscape(owner), url.PathEscape(repo))
	if ref != "" {
		zipURL = fmt.Sprintf("https://codeload.github.com/%s/%s/zip/refs/heads/%s", url.PathEscape(owner), url.PathEscape(repo), ref)
	}
	reqCtx, cancel := context.WithTimeout(ctx, gitHubFetchTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, zipURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "DEEIX-Chat-Skill-Importer")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("github zip status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxGitHubPackageBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxGitHubPackageBytes {
		return nil, fmt.Errorf("github zip too large")
	}
	return data, nil
}

// filterGitHubSubdir 从仓库 zip 中裁出子目录，并重建为以 skill/ 为根目录的技能包。
func filterGitHubSubdir(data []byte, subdir string) ([]byte, error) {
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	prefix := strings.Trim(subdir, "/") + "/"
	var buf bytes.Buffer
	writer := zip.NewWriter(&buf)
	count := 0
	var total int64
	for _, file := range reader.File {
		name := strings.TrimPrefix(strings.ReplaceAll(file.Name, "\\", "/"), "/")
		separator := strings.Index(name, "/")
		if separator < 0 {
			continue
		}
		repoRelative := name[separator+1:]
		if !strings.HasPrefix(repoRelative, prefix) || strings.HasSuffix(name, "/") {
			continue
		}
		if file.Mode()&os.ModeSymlink != 0 {
			return nil, errGitHubPackageInvalid
		}
		inner := strings.TrimPrefix(repoRelative, prefix)
		if inner == "" || strings.HasPrefix(inner, "../") || strings.Contains(inner, "/../") {
			return nil, errGitHubPackageInvalid
		}
		if file.UncompressedSize64 > maxGitHubPackageUncompressedBytes ||
			total+int64(file.UncompressedSize64) > maxGitHubPackageUncompressedBytes {
			return nil, errGitHubPackageTooLarge
		}
		if count >= maxGitHubPackageFiles {
			return nil, errGitHubPackageTooLarge
		}
		total += int64(file.UncompressedSize64)
		count++
		header := file.FileHeader
		header.Name = path.Join("skill", inner)
		target, err := writer.CreateHeader(&header)
		if err != nil {
			_ = writer.Close()
			return nil, err
		}
		source, err := file.Open()
		if err != nil {
			_ = writer.Close()
			return nil, err
		}
		_, copyErr := io.Copy(target, io.LimitReader(source, maxGitHubPackageUncompressedBytes+1))
		_ = source.Close()
		if copyErr != nil {
			_ = writer.Close()
			return nil, copyErr
		}
	}
	if count == 0 {
		return nil, errGitHubPackageInvalid
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
