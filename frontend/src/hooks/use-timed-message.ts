"use client";

import { useEffect, useState } from "react";

// しばらくしたら消える知らせ（トースト）の文言を持つ。show で出し、durationMs たったら null に戻す。
export function useTimedMessage(
  durationMs: number,
): [message: string | null, show: (message: string) => void] {
  const [message, setMessage] = useState<string | null>(null);

  useEffect(() => {
    if (!message) return;
    const timer = window.setTimeout(() => setMessage(null), durationMs);
    return () => window.clearTimeout(timer);
  }, [message, durationMs]);

  return [message, setMessage];
}
