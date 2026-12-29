import { sandboxDocumentHead } from "@/shared/lib/sandbox-document";
import type { HTMLVisualThemeSnapshot } from "@/shared/lib/html-visual-theme";

const HTML_PREVIEW_LANGUAGES = new Set(["html", "htm", "xhtml"]);
const FULL_HTML_DOCUMENT_RE = /^\s*(?:<!doctype\s+html|<html\b)/i;
const HEAD_BLOCK_RE = /<head\b[^>]*>([\s\S]*?)<\/head\s*>/i;
const BODY_BLOCK_RE = /<body\b[^>]*>([\s\S]*?)<\/body\s*>/i;
const DOCTYPE_RE = /<!doctype\s+[^>]*>/gi;
const HTML_OPEN_RE = /<html\b[^>]*>/gi;
const HTML_CLOSE_RE = /<\/html\s*>/gi;
const HEAD_OPEN_RE = /<head\b[^>]*>/gi;
const HEAD_CLOSE_RE = /<\/head\s*>/gi;
const BODY_OPEN_RE = /<body\b[^>]*>/gi;
const BODY_CLOSE_RE = /<\/body\s*>/gi;
const CSP_META_RE = /<meta\b[^>]*http-equiv\s*=\s*["']?content-security-policy["']?[^>]*>/gi;
const TITLE_BLOCK_RE = /<title\b[^>]*>[\s\S]*?<\/title\s*>/gi;

/**
 * 判断代码块是否应当提供 HTML 成品预览入口：
 * 显式标注 html/htm/xhtml，或内容本身是完整的 <!DOCTYPE html>/<html> 文档。
 */
export function isPreviewableHTMLCodeBlock(language: string, code: string): boolean {
  const normalized = language.trim().toLowerCase();
  if (HTML_PREVIEW_LANGUAGES.has(normalized)) {
    return code.trim().length > 0;
  }
  return FULL_HTML_DOCUMENT_RE.test(code);
}

/**
 * 把模型生成的 HTML 片段/完整文档包装成带 CSP 与主题变量的沙箱预览文档。
 * 复用 sandboxDocumentHead 的安全头和运行时错误提示，避免预览绕过站点 CSP。
 */
export function buildHTMLPreviewDocument(
  code: string,
  theme: HTMLVisualThemeSnapshot,
  title = "HTML Preview",
): string {
  const safeHead = sandboxDocumentHead(title, theme);
  const userHeadRaw = HEAD_BLOCK_RE.exec(code)?.[1]?.trim() ?? "";
  const userHead = userHeadRaw
    .replace(CSP_META_RE, "")
    .replace(TITLE_BLOCK_RE, "");
  const bodyMatch = BODY_BLOCK_RE.exec(code);
  const body = bodyMatch
    ? bodyMatch[1]
    : code
        .replace(DOCTYPE_RE, "")
        .replace(HTML_OPEN_RE, "")
        .replace(HTML_CLOSE_RE, "")
        .replace(HEAD_BLOCK_RE, "")
        .replace(HEAD_OPEN_RE, "")
        .replace(HEAD_CLOSE_RE, "")
        .replace(BODY_OPEN_RE, "")
        .replace(BODY_CLOSE_RE, "")
        .trim();
  return [
    "<!doctype html><html><head>",
    safeHead,
    userHead,
    "</head><body>",
    body,
    "</body></html>",
  ].join("");
}
