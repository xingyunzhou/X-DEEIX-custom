"use client";

import * as React from "react";

import { useAuthSession } from "@/shared/auth/auth-session-context";
import { updateUserSettings, useUserSettings } from "@/shared/model/user-settings-store";

export const WEB_SEARCH_SETTING_KEY = "chat.web_search";

// 联网搜索开关：读取用户设置 chat.web_search（跨设备持久化），
// 后端在发送消息时据此注入 Exa web_search 平台工具。
export function useChatWebSearch() {
  const { accessToken } = useAuthSession();
  const { settings, loaded } = useUserSettings();
  const enabled = loaded && settings[WEB_SEARCH_SETTING_KEY] === "true";

  const setEnabled = React.useCallback(
    (next: boolean) => {
      if (!accessToken) {
        return;
      }
      void updateUserSettings(accessToken, {
        [WEB_SEARCH_SETTING_KEY]: next ? "true" : "false",
      }).catch(() => undefined);
    },
    [accessToken],
  );

  return {
    enabled,
    setEnabled,
  };
}
