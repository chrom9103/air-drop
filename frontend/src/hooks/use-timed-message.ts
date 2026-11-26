"use client";

import { useEffect, useState } from "react";

// しばらくしたら消える知らせ（トースト）の文言を持つ。show で出し、durationMs たったら null に戻す。
// 出すたびに番号を変えて、同じ文言を続けて出したときもタイマーをかけ直す（あとの知らせの分だけ出す）。
export function useTimedMessage(
  durationMs: number,
): [message: string | null, show: (message: string) => void] {
  const [entry, setEntry] = useState<{ id: number; text: string } | null>(null);

  useEffect(() => {
    if (!entry) return;
    const timer = window.setTimeout(() => setEntry(null), durationMs);
    return () => window.clearTimeout(timer);
  }, [entry, durationMs]);

  return [
    entry?.text ?? null,
    (text) => setEntry((prev) => ({ id: (prev?.id ?? 0) + 1, text })),
  ];
}
