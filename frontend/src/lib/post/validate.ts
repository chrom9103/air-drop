// 投稿（C1）の入力の検査（docs/pages/post.md、docs/api/v1/drops.md）。
// React やブラウザに依存しないので、node のテストで確かめる。
// 入力の中身は個人情報なので、console に出さない（docs/logging-and-errors.md）。

import { checkNickname, NICKNAME_MAX_LENGTH } from "@/lib/me/nickname";

// 本文の上限。サーバー（Huma の maxLength）と同じく、コードポイントで数える。
export const BODY_MAX_LENGTH = 140;

// 文字数。絵文字なども 1 字として数える（サーバーの utf8.RuneCountInString と同じ）。
export function countChars(s: string): number {
  return [...s].length;
}

export type BodyCheck =
  // 本文なし（空、または空白だけ）。送るときは null にする。
  | { kind: "empty" }
  // 送ってよい。value は入力のまま（前後の空白と改行も残す。サーバーも手を加えずに保存する）。
  | { kind: "ok"; value: string }
  // 上限を超えた。over は超えた字数。
  | { kind: "too_long"; over: number }
  // U+0000 を含む（PostgreSQL の text に保存できず、サーバーが 400 で断る）。
  | { kind: "invalid" };

// 本文を確かめる。数えるのは送るままの文字列（前後の空白と改行を含む）で、サーバーと同じ。
// 空白だけかどうかは String.prototype.trim で見る（サーバーの me.IsTrimSpace と同じ文字を除く）。
export function checkBody(raw: string): BodyCheck {
  if (raw.trim() === "") return { kind: "empty" };
  if (raw.includes("\u0000")) return { kind: "invalid" };
  const length = countChars(raw);
  if (length > BODY_MAX_LENGTH) {
    return { kind: "too_long", over: length - BODY_MAX_LENGTH };
  }
  return { kind: "ok", value: raw };
}

export type HandleNameCheck =
  // 空欄（空白だけを含む）。送るときは null にし、ニックネームで投稿される。
  | { kind: "empty" }
  // 送ってよい。value は前後の空白を除いたもの。
  | { kind: "ok"; value: string }
  | { kind: "too_long"; over: number }
  | { kind: "invalid" };

// ハンドルネームを確かめる。ニックネームと同じ制限（前後の空白を除いて 1〜16 字）。
export function checkHandleName(raw: string): HandleNameCheck {
  const value = raw.trim();
  if (value === "") return { kind: "empty" };
  if (checkNickname(value).ok) return { kind: "ok", value };
  const length = countChars(value);
  if (length > NICKNAME_MAX_LENGTH) {
    return { kind: "too_long", over: length - NICKNAME_MAX_LENGTH };
  }
  return { kind: "invalid" };
}

export type DraftText = { bodyText: string; handleName: string };

// 欄のそばに出すエラーの文言。エラーでなければ null。空のうちは欄を赤くしない。
// 文言は案（デザインキャンバス「C1 バリデーション一覧」）。
export function bodyError(check: BodyCheck): string | null {
  if (check.kind === "too_long") {
    return `${check.over}字多いです。${BODY_MAX_LENGTH}字以内にしてください`;
  }
  if (check.kind === "invalid") return "使えない文字が含まれています";
  return null;
}

export function handleNameError(check: HandleNameCheck): string | null {
  if (check.kind === "too_long") {
    return `${check.over}字多いです。${NICKNAME_MAX_LENGTH}字以内にしてください`;
  }
  if (check.kind === "invalid") return "使えない文字が含まれています";
  return null;
}

export type PreviewReadiness =
  | { ready: true }
  // reason は「プレビューを見る」の下に出す、押せない理由（visual-design.md 2.6）。
  | { ready: false; reason: string };

// 「プレビューを見る」を押せるか。本文・写真・音声のどれかがあり、本文は空か正しく、ハンドルネームが空欄か正しいこと。
export function previewReadiness(
  draft: DraftText & { image: object | null; audio: object | null },
): PreviewReadiness {
  const body = checkBody(draft.bodyText);
  const handle = checkHandleName(draft.handleName);
  const errors = (bodyError(body) ? 1 : 0) + (handleNameError(handle) ? 1 : 0);
  if (errors > 0) {
    return {
      ready: false,
      reason:
        errors > 1
          ? `赤い欄を直すと、プレビューを見られます（${errors}か所）`
          : "赤い欄を直すと、プレビューを見られます",
    };
  }
  if (body.kind === "empty" && draft.image === null && draft.audio === null) {
    return {
      ready: false,
      reason: "テキスト・写真・音声のどれか1つを入れてください",
    };
  }
  return { ready: true };
}
