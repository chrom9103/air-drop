// 自分の状態（GET /v1/me）の形。docs/api/v1/me.md に合わせる。
// API-01 で OpenAPI から生成された型に置き換えるまでの仮の型。

export type Me = {
  role: "user" | "admin";
  nickname: string | null;
  guidelines_agreed: boolean;
  suspended: boolean;
  o2: { ready: boolean; ready_at: string | null };
};

// API の失敗を表す。code は docs/api/README.md のエラーコードに合わせる。
export type MeError = {
  ok: false;
  status: number;
  code: "invalid_request" | "guidelines_required" | "unauthorized";
};

export type MeResult = { ok: true; me: Me } | MeError;
