"use client";

import { Download, X } from "lucide-react";
import { useTranslations } from "next-intl";
import * as React from "react";
import { createPortal } from "react-dom";

import { Button } from "@/components/ui/button";
import { useTheme } from "@/shared/components/theme-provider";
import { downloadBlob } from "@/shared/lib/export-download";
import { buildHTMLPreviewDocument } from "@/shared/lib/html-document-preview";
import type { HTMLVisualThemeSnapshot } from "@/shared/lib/html-visual-theme";
import { captureHTMLVisualThemeSnapshot } from "@/shared/lib/html-visual-theme";
import { SANDBOX_IFRAME_PERMISSIONS } from "@/shared/lib/sandbox-document";

type HTMLPreviewPanelProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  code: string;
  title?: string;
};

// 轻量 HTML 成品预览：右侧抽屉 + 沙箱 iframe，支持下载原始单文件 HTML。
export function HTMLPreviewPanel({ open, onOpenChange, code, title }: HTMLPreviewPanelProps) {
  const t = useTranslations("chat.markdown");
  const { resolvedTheme } = useTheme();
  const [theme, setTheme] = React.useState<HTMLVisualThemeSnapshot>({
    colorScheme: "light",
    variables: [],
  });
  const [mounted, setMounted] = React.useState(false);

  React.useEffect(() => {
    setMounted(true);
  }, []);

  React.useEffect(() => {
    if (!open) {
      return;
    }
    setTheme(captureHTMLVisualThemeSnapshot(resolvedTheme === "dark" ? "dark" : "light"));
  }, [open, resolvedTheme]);

  React.useEffect(() => {
    if (!open) {
      return;
    }
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === "Escape") {
        event.preventDefault();
        onOpenChange(false);
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [onOpenChange, open]);

  const documentHTML = React.useMemo(
    () => buildHTMLPreviewDocument(code, theme, title || "HTML Preview"),
    [code, theme, title],
  );

  const handleDownload = React.useCallback(() => {
    downloadBlob(new Blob([code], { type: "text/html;charset=utf-8" }), "index.html");
  }, [code]);

  if (!open || !mounted) {
    return null;
  }

  return createPortal(
    <div className="fixed inset-0 z-[100] flex justify-end">
      <button
        type="button"
        aria-label={t("closeHTMLPreview")}
        className="absolute inset-0 bg-black/35 outline-none"
        onClick={() => onOpenChange(false)}
      />
      <section
        role="dialog"
        aria-modal="true"
        aria-label={title || t("htmlPreviewTitle")}
        className="relative flex h-full w-full max-w-[min(760px,92vw)] flex-col border-l border-border bg-background shadow-2xl"
      >
        <header className="flex h-12 shrink-0 items-center justify-between gap-2 border-b border-border px-3">
          <div className="min-w-0 truncate text-sm font-medium text-foreground">
            {title || t("htmlPreviewTitle")}
          </div>
          <div className="flex shrink-0 items-center gap-1">
            <Button
              type="button"
              variant="ghost"
              size="sm"
              className="h-8 gap-1.5 px-2 text-xs"
              onClick={handleDownload}
            >
              <Download className="size-3.5" strokeWidth={1.7} />
              {t("downloadHTML")}
            </Button>
            <Button
              type="button"
              variant="ghost"
              size="icon"
              className="size-8"
              aria-label={t("closeHTMLPreview")}
              title={t("closeHTMLPreview")}
              onClick={() => onOpenChange(false)}
            >
              <X className="size-4" strokeWidth={1.7} />
            </Button>
          </div>
        </header>
        <iframe
          title={title || t("htmlPreviewTitle")}
          sandbox="allow-scripts"
          allow={SANDBOX_IFRAME_PERMISSIONS}
          referrerPolicy="no-referrer"
          srcDoc={documentHTML}
          className="min-h-0 w-full flex-1 bg-white"
        />
      </section>
    </div>,
    document.body,
  );
}
