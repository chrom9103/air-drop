"use client";

import { useEffect, useState } from "react";
import { fetchMe } from "@/lib/me/api";

// enabled が true になるたびに GET /v1/me でニックネームを読む（C1 のプレースホルダーと、P2 の表示名に使う）。
// 読めなければ null のまま。401 のときは onLoginRequired を呼ぶ。
// ニックネームは個人情報なので、console に出さない。
export function useNickname(
  enabled: boolean,
  onLoginRequired: () => void,
): string | null {
  const [nickname, setNickname] = useState<string | null>(null);

  useEffect(() => {
    if (!enabled) return;
    let active = true;
    void fetchMe().then((r) => {
      if (!active) return;
      if (r.ok) {
        setNickname(r.me.nickname);
        return;
      }
      if (r.code === "unauthorized") onLoginRequired();
    });
    return () => {
      active = false;
    };
  }, [enabled, onLoginRequired]);

  return nickname;
}
