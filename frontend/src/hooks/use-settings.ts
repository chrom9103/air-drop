"use client";

import { useEffect, useState } from "react";
import { getErrorMessage } from "@/lib/api/error-messages";
import { fetchMe } from "@/lib/me/api";
import { readDiscordName } from "@/lib/settings/discord";

export type SettingsState =
  | { phase: "loading" }
  | { phase: "error"; message: string }
  | {
      phase: "ready";
      nickname: string | null;
      discordName: string | null;
      // 運営か（profiles.role = 'admin'）。運営なら「管理画面」の行を出す（FE-20）。
      isAdmin: boolean;
    };

export type SettingsControls = {
  state: SettingsState;
  // 読み込みに失敗したときの「もう一度試す」。
  reload: () => void;
  // ニックネームを変えられたら、読み直さずにカードの名前を新しくする。
  setNickname: (nickname: string | null) => void;
};

// 設定（D3）を開くたびに、GET /v1/me のニックネームと、セッションの Discord の名前を読む。
// 開き直したときは、読み終えるまで前の値を出したままにする（シートが跳ねないように）。
// 401 のときは onLoginRequired を呼ぶ。ニックネームと Discord の名前は個人情報なので、console に出さない。
export function useSettings(
  enabled: boolean,
  onLoginRequired: () => void,
): SettingsControls {
  const [state, setState] = useState<SettingsState>({ phase: "loading" });
  // 読み込み直すたびに増やす。useEffect がこれを見て、もう一度読む。
  const [loadCount, setLoadCount] = useState(0);

  useEffect(() => {
    if (!enabled) return;
    let active = true;
    void Promise.all([fetchMe(), readDiscordName()]).then(
      ([r, discordName]) => {
        if (!active) return;
        if (r.ok) {
          setState({
            phase: "ready",
            nickname: r.me.nickname,
            discordName,
            isAdmin: r.me.role === "admin",
          });
          return;
        }
        if (r.code === "unauthorized") {
          onLoginRequired();
          return;
        }
        setState({ phase: "error", message: getErrorMessage(r.code) });
      },
    );
    return () => {
      active = false;
    };
  }, [enabled, onLoginRequired, loadCount]);

  return {
    state,
    reload: () => {
      setState({ phase: "loading" });
      setLoadCount((n) => n + 1);
    },
    setNickname: (nickname) =>
      setState((s) => (s.phase === "ready" ? { ...s, nickname } : s)),
  };
}
