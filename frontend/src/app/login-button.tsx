"use client";

import { useEffect, useState } from "react";
import { signInWithDiscord } from "@/lib/supabase/auth";
import { createClient } from "@/lib/supabase/client";

// 「Discordでログイン」ボタン。押すと Discord の認証へ移動する。
// ログイン済みのときは文言を「ログイン済み」に変える。
export function LoginButton() {
  const [pending, setPending] = useState(false);
  const [failed, setFailed] = useState(false);
  const [signedIn, setSignedIn] = useState(false);

  useEffect(() => {
    let active = true;
    async function checkSession() {
      try {
        const { data } = await createClient().auth.getClaims();
        if (active) {
          setSignedIn(data !== null);
        }
      } catch {
        // 確認できなければ、ログイン前の表示のまま
      }
    }
    void checkSession();
    return () => {
      active = false;
    };
  }, []);

  async function handleClick() {
    setPending(true);
    setFailed(false);
    try {
      const error = await signInWithDiscord();
      if (error) {
        setFailed(true);
        setPending(false);
      }
    } catch {
      setFailed(true);
      setPending(false);
    }
  }

  return (
    <div className="space-y-2">
      <button type="button" onClick={handleClick} disabled={pending}>
        {signedIn ? "ログイン済み" : "Discordでログイン"}
      </button>
      {failed && (
        <p role="alert" className="text-sm text-red-600">
          ログインを開始できませんでした。時間をおいてもう一度お試しください。
        </p>
      )}
    </div>
  );
}
