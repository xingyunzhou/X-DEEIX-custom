"use client";

import * as React from "react";
import { useTranslations } from "next-intl";
import {
  closestCenter,
  DndContext,
  type DragEndEvent,
  KeyboardSensor,
  type Modifier,
  PointerSensor,
  useSensor,
  useSensors,
} from "@dnd-kit/core";
import {
  arrayMove,
  SortableContext,
  sortableKeyboardCoordinates,
  useSortable,
  verticalListSortingStrategy,
} from "@dnd-kit/sortable";
import { CSS } from "@dnd-kit/utilities";
import { GripVertical, Loader2, Plus, ScrollText, Zap } from "lucide-react";
import { toast } from "sonner";

import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { InputGroupButton } from "@/components/ui/input-group";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";
import { Textarea } from "@/components/ui/textarea";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import {
  createMyPromptPreset,
  listVisiblePromptPresets,
  updateMyPromptPreset,
} from "@/shared/api/prompt-presets";
import type { PromptPresetDTO } from "@/shared/api/prompt-presets.types";
import { resolveAccessToken } from "@/shared/auth/resolve-access-token";

// 快捷消息是纵向列表，只在上下方向拖动，避免左右无限拖出弹层。
const restrictToVerticalAxis: Modifier = ({ transform }) => ({
  ...transform,
  x: 0,
});

type ChatQuickPromptsProps = {
  draft: string;
  disabled?: boolean;
  onDraftChange: (value: string) => void;
};

type QuickPromptRowProps = {
  prompt: PromptPresetDTO;
  nodeRef?: (node: HTMLElement | null) => void;
  dragHandle?: React.ReactNode;
  className?: string;
  style?: React.CSSProperties;
  onSelect: (prompt: PromptPresetDTO) => void;
};

function QuickPromptRow({ prompt, nodeRef, dragHandle, className, style, onSelect }: QuickPromptRowProps) {
  return (
    <div
      ref={nodeRef}
      style={style}
      className={[
        "group flex w-full min-w-0 items-start gap-1 rounded-md transition-colors hover:bg-accent",
        className ?? "",
      ].join(" ")}
    >
      <button
        type="button"
        className="flex min-w-0 flex-1 items-start gap-2 rounded-md px-2 py-1.5 text-left outline-none focus-visible:bg-accent"
        onClick={() => onSelect(prompt)}
      >
        <ScrollText className="mt-0.5 size-3.5 shrink-0 text-muted-foreground/70" strokeWidth={1.8} />
        <span className="min-w-0 flex-1">
          <span className="block truncate text-[11px] font-medium text-foreground">
            {prompt.title || prompt.trigger}
          </span>
          {prompt.description ? (
            <span className="block truncate text-[10px] text-muted-foreground">{prompt.description}</span>
          ) : null}
          <span className="mt-0.5 line-clamp-2 text-[10px] leading-4 text-muted-foreground/80">
            {prompt.content}
          </span>
        </span>
      </button>
      {dragHandle ? (
        <span className="flex size-6 shrink-0 items-center justify-center self-center opacity-100 transition-opacity focus-within:opacity-100 sm:opacity-0 sm:group-hover:opacity-100">
          {dragHandle}
        </span>
      ) : null}
    </div>
  );
}

function SortableQuickPromptRow({
  prompt,
  dragLabel,
  disabled,
  onSelect,
}: {
  prompt: PromptPresetDTO;
  dragLabel: string;
  disabled: boolean;
  onSelect: (prompt: PromptPresetDTO) => void;
}) {
  const { attributes, isDragging, listeners, setNodeRef, transform, transition } = useSortable({
    id: prompt.id,
    disabled,
  });
  const style: React.CSSProperties = {
    transform: CSS.Transform.toString(transform),
    transition,
    zIndex: isDragging ? 10 : undefined,
    position: isDragging ? "relative" : undefined,
  };
  return (
    <QuickPromptRow
      prompt={prompt}
      nodeRef={setNodeRef}
      className={isDragging ? "bg-accent shadow-xs" : undefined}
      style={style}
      onSelect={onSelect}
      dragHandle={
        <button
          type="button"
          {...attributes}
          {...listeners}
          aria-label={dragLabel}
          title={dragLabel}
          className="flex size-6 items-center justify-center rounded-md outline-none focus-visible:bg-accent"
          onClick={(event) => event.stopPropagation()}
        >
          <GripVertical className="size-3.5" strokeWidth={1.8} />
        </button>
      }
    />
  );
}

// 快捷消息：展示可见的提示词预设，点击把内容插入输入框；也可在弹层内新增快捷消息。
export function ChatQuickPrompts({ draft, disabled, onDraftChange }: ChatQuickPromptsProps) {
  const t = useTranslations("chat.composer");
  const [open, setOpen] = React.useState(false);
  const [prompts, setPrompts] = React.useState<PromptPresetDTO[]>([]);
  const [loading, setLoading] = React.useState(false);
  const [loadFailed, setLoadFailed] = React.useState(false);
  const [formOpen, setFormOpen] = React.useState(false);
  const [title, setTitle] = React.useState("");
  const [content, setContent] = React.useState("");
  const [saving, setSaving] = React.useState(false);
  const [saveFailed, setSaveFailed] = React.useState(false);
  const [orderSaving, setOrderSaving] = React.useState(false);
  const draftRef = React.useRef(draft);
  draftRef.current = draft;
  const sensors = useSensors(
    useSensor(PointerSensor, { activationConstraint: { distance: 6 } }),
    useSensor(KeyboardSensor, { coordinateGetter: sortableKeyboardCoordinates }),
  );
  const userPrompts = React.useMemo(() => prompts.filter((item) => item.scope === "user"), [prompts]);
  const builtinPrompts = React.useMemo(() => prompts.filter((item) => item.scope !== "user"), [prompts]);

  const loadPrompts = React.useCallback(async () => {
    setLoading(true);
    setLoadFailed(false);
    try {
      const token = await resolveAccessToken();
      if (!token) {
        setLoadFailed(true);
        return;
      }
      const page = await listVisiblePromptPresets(token, { pageSize: 50 });
      setPrompts(page.results.filter((item) => item.enabled));
    } catch {
      setLoadFailed(true);
    } finally {
      setLoading(false);
    }
  }, []);

  React.useEffect(() => {
    if (open) {
      void loadPrompts();
    }
  }, [loadPrompts, open]);

  const insertPrompt = React.useCallback(
    (prompt: PromptPresetDTO) => {
      const current = draftRef.current.replace(/\s+$/, "");
      onDraftChange(current ? `${current}\n\n${prompt.content}` : prompt.content);
      setOpen(false);
      setFormOpen(false);
    },
    [onDraftChange],
  );

  const handleDragEnd = React.useCallback(
    async (event: DragEndEvent) => {
      const { active, over } = event;
      if (!over || active.id === over.id || orderSaving) {
        return;
      }
      const previous = prompts;
      const previousUserPrompts = previous.filter((item) => item.scope === "user");
      const oldIndex = previousUserPrompts.findIndex((item) => item.id === active.id);
      const newIndex = previousUserPrompts.findIndex((item) => item.id === over.id);
      if (oldIndex < 0 || newIndex < 0) {
        return;
      }
      const reorderedUserPrompts = arrayMove(previousUserPrompts, oldIndex, newIndex);
      setPrompts([...reorderedUserPrompts, ...previous.filter((item) => item.scope !== "user")]);
      setOrderSaving(true);
      try {
        const token = await resolveAccessToken();
        if (!token) {
          throw new Error("missing access token");
        }
        await Promise.all(
          reorderedUserPrompts.map((item, index) =>
            updateMyPromptPreset(token, item.id, { sortOrder: index + 1 }),
          ),
        );
      } catch {
        setPrompts(previous);
        toast.error(t("quickPromptOrderSaveFailed"));
      } finally {
        setOrderSaving(false);
      }
    },
    [orderSaving, prompts, t],
  );

  const resetForm = React.useCallback(() => {
    setTitle("");
    setContent("");
    setSaveFailed(false);
  }, []);

  const savePrompt = React.useCallback(async () => {
    const normalizedTitle = title.trim();
    const normalizedContent = content.trim();
    if (!normalizedTitle || !normalizedContent || saving) {
      return;
    }
    setSaving(true);
    setSaveFailed(false);
    try {
      const token = await resolveAccessToken();
      if (!token) {
        setSaveFailed(true);
        return;
      }
      const data = await createMyPromptPreset(token, {
        title: normalizedTitle,
        trigger: normalizedTitle,
        content: normalizedContent,
      });
      setPrompts((current) => [data.promptPreset, ...current]);
      resetForm();
      setFormOpen(false);
    } catch {
      setSaveFailed(true);
    } finally {
      setSaving(false);
    }
  }, [content, resetForm, saving, title]);

  return (
    <Popover
      open={open}
      onOpenChange={(nextOpen) => {
        setOpen(nextOpen);
        if (!nextOpen) {
          setFormOpen(false);
          resetForm();
        }
      }}
    >
      <Tooltip>
        <TooltipTrigger asChild>
          <PopoverTrigger asChild>
            <InputGroupButton
              type="button"
              variant="ghost"
              size="icon-sm"
              className="size-7 rounded-md text-muted-foreground hover:text-foreground sm:size-8"
              disabled={disabled}
              aria-label={t("quickPrompts")}
            >
              <Zap className="size-4" strokeWidth={1.6} />
            </InputGroupButton>
          </PopoverTrigger>
        </TooltipTrigger>
        <TooltipContent side="top" className="text-xs">
          {t("quickPrompts")}
        </TooltipContent>
      </Tooltip>
      <PopoverContent
        side="top"
        align="start"
        sideOffset={8}
        data-quick-prompts-popover-content
        className="w-[20rem] p-1.5"
        onPointerDown={(event) => event.stopPropagation()}
        onMouseDown={(event) => event.stopPropagation()}
        onClick={(event) => event.stopPropagation()}
        onPointerDownOutside={(event) => {
          const target = event.target as HTMLElement | null;
          if (target?.closest("[data-quick-prompts-popover-content]")) {
            event.preventDefault();
          }
        }}
        onFocusOutside={(event) => {
          const target = event.target as HTMLElement | null;
          if (target?.closest("[data-quick-prompts-popover-content]")) {
            event.preventDefault();
          }
        }}
      >
        <div className="flex items-center justify-between gap-2 px-1.5 pb-1">
          <span className="text-[11px] font-medium text-muted-foreground">{t("quickPrompts")}</span>
          <Button
            type="button"
            size="sm"
            variant="ghost"
            className="h-6 gap-1 px-1.5 text-[11px]"
            onClick={() => {
              setFormOpen((current) => !current);
              setSaveFailed(false);
            }}
          >
            <Plus className="size-3" strokeWidth={2} />
            {t("quickPromptAdd")}
          </Button>
        </div>

        {formOpen ? (
          <div className="space-y-1.5 px-1 pb-1">
            <Input
              value={title}
              onChange={(event) => setTitle(event.target.value)}
              onKeyDown={(event) => event.stopPropagation()}
              placeholder={t("quickPromptTitlePlaceholder")}
              maxLength={64}
              className="h-7 text-xs"
            />
            <Textarea
              value={content}
              onChange={(event) => setContent(event.target.value)}
              onKeyDown={(event) => event.stopPropagation()}
              placeholder={t("quickPromptContentPlaceholder")}
              rows={4}
              maxLength={10000}
              className="min-h-20 resize-none text-xs"
            />
            {saveFailed ? <p className="text-[10px] text-destructive">{t("quickPromptSaveFailed")}</p> : null}
            <div className="flex justify-end gap-1">
              <Button
                type="button"
                size="sm"
                variant="ghost"
                className="h-6 px-2 text-[11px]"
                disabled={saving}
                onClick={() => {
                  setFormOpen(false);
                  resetForm();
                }}
              >
                {t("quickPromptCancel")}
              </Button>
              <Button
                type="button"
                size="sm"
                className="h-6 px-2 text-[11px]"
                disabled={saving || !title.trim() || !content.trim()}
                onClick={() => void savePrompt()}
              >
                {saving ? <Loader2 className="size-3 animate-spin" strokeWidth={2} /> : null}
                {saving ? t("quickPromptSaving") : t("quickPromptSave")}
              </Button>
            </div>
          </div>
        ) : (
          <div className="max-h-64 overflow-y-auto overscroll-contain">
            {loading ? (
              <div className="flex items-center gap-2 px-2 py-3 text-[11px] text-muted-foreground">
                <Loader2 className="size-3 animate-spin" strokeWidth={2} />
                {t("quickPromptLoading")}
              </div>
            ) : loadFailed ? (
              <p className="px-2 py-3 text-[11px] text-destructive">{t("quickPromptLoadFailed")}</p>
            ) : prompts.length === 0 ? (
              <p className="px-2 py-3 text-[11px] text-muted-foreground">{t("quickPromptEmpty")}</p>
            ) : (
              <DndContext
                sensors={sensors}
                collisionDetection={closestCenter}
                modifiers={[restrictToVerticalAxis]}
                onDragEnd={handleDragEnd}
              >
                <SortableContext
                  items={userPrompts.map((item) => item.id)}
                  strategy={verticalListSortingStrategy}
                >
                  <div className="flex flex-col gap-0.5">
                    {userPrompts.map((prompt) => (
                      <SortableQuickPromptRow
                        key={prompt.id}
                        prompt={prompt}
                        dragLabel={t("quickPromptDragHandle")}
                        disabled={orderSaving}
                        onSelect={insertPrompt}
                      />
                    ))}
                  </div>
                </SortableContext>
                {builtinPrompts.length > 0 ? (
                  <div className="flex flex-col gap-0.5">
                    {builtinPrompts.map((prompt) => (
                      <QuickPromptRow
                        key={prompt.id}
                        prompt={prompt}
                        onSelect={insertPrompt}
                      />
                    ))}
                  </div>
                ) : null}
              </DndContext>
            )}
          </div>
        )}
      </PopoverContent>
    </Popover>
  );
}
