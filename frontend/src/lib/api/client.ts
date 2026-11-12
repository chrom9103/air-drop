import { createClient } from "../supabase/client";

// Orval が生成した関数から呼ばれる共通の通信処理（orval.config.ts の override.mutator）。
// Bearer の付与と、JSON 以外・空の応答の処理をここで行う。
// 応答の詳細（detail・errors・本文・例外メッセージ）は返さず、画面に出せるのは code だけにする
// （docs/logging-and-errors.md §3.3、docs/api/README.md §3.2）。
//
// 失敗の返し方（利用側はこの両方を扱う。docs/frontend.md §2）:
// - HTTP のエラー応答（非 2xx）は、JSON でなくても `{ data: { code }, status, headers }` として返す。
//   生成された型の「エラー」の分岐で扱える。
// - 2xx なのに型どおりの JSON が読めない応答（空の 200・null を含む）と、通信そのものの失敗は
//   ApiClientError を投げる。生成された型の「成功」の分岐に、エラーの形や空の data を入れないため。
//   例外は、型に data を持たない 204・205・304 だけ（data は undefined）。
// - 呼び出し側が中断したとき（signal）は、呼び出し側が渡した reason をそのまま投げる。
//   タイムアウトは ApiClientError（network_error）になる。

// 投げる失敗を表す。message は固定文言で、応答の本文や例外の内容は含めない。
export class ApiClientError extends Error {
  readonly code: string;
  readonly status?: number;

  constructor(code: string, status?: number) {
    super("API request failed");
    this.name = "ApiClientError";
    this.code = code;
    this.status = status;
  }
}

// 本文を持たない応答。生成された型に data が無いので、data は undefined で返す。
const NO_BODY_STATUSES = [204, 205, 304];

// 既定のタイムアウト（ミリ秒）。API 仕様に値はないため仮の値（docs/frontend.md §2）。
// トークンの取得と通信の両方に効く。呼び出し側が signal を渡したときも常に併用する。
const DEFAULT_TIMEOUT_MS = 15_000;

// Bearer に載せるトークンを取る。
// getSession はブラウザに保存されたセッションを返し、期限が近ければ自動で更新する。
// サーバーでの検証は行わない。署名と有効期限は Go 側が JWKS で検証する（docs/api/README.md §2）。
// 検証されなかった場合は 401（unauthorized）で返り、画面がログインへ誘導する（docs/api/README.md §5）。
// getSession の更新は認証サーバーへの通信を含むので、呼び出し側で中断・タイムアウトと競合させる。
async function getAccessToken(): Promise<string | undefined> {
  // Supabase の設定がない（環境変数の欠落）ときは例外を投げ、呼び出し元で表面化させる。
  // 設定漏れを、Bearer なしの 401（「ログインし直してください」）に見せないため。
  const supabase = createClient();
  try {
    const { data } = await supabase.auth.getSession();
    return data.session?.access_token;
  } catch {
    // セッションが読めないときは Bearer を付けずに送る。サーバーが 401 を返す。
    return undefined;
  }
}

// promise を signal と競合させる。signal が中断されたら、その reason で reject する。
function raceWithSignal<T>(
  promise: Promise<T>,
  signal: AbortSignal,
): Promise<T> {
  return new Promise<T>((resolve, reject) => {
    if (signal.aborted) {
      promise.catch(() => undefined);
      reject(signal.reason);
      return;
    }
    const onAbort = () => reject(signal.reason);
    signal.addEventListener("abort", onAbort, { once: true });
    promise
      .then(resolve, reject)
      .finally(() => signal.removeEventListener("abort", onAbort));
  });
}

// 中断されたときに投げるもの。呼び出し側の中断なら、呼び出し側の reason をそのまま返す。
// それ以外（既定のタイムアウト）は network_error にする。
function abortOutcome(callerSignal: AbortSignal | null | undefined): unknown {
  if (callerSignal?.aborted) {
    return callerSignal.reason;
  }
  return new ApiClientError("network_error");
}

function parseJson(text: string): unknown {
  try {
    return JSON.parse(text) as unknown;
  } catch {
    return undefined;
  }
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

// JSON で code が返らなかったエラーに付ける code（docs/api/README.md §5 に合わせる）。
function fallbackCode(status: number): string | undefined {
  if (status === 401) {
    return "unauthorized";
  }
  if (status === 429) {
    return "rate_limited";
  }
  if (status >= 500) {
    // Cloud Run や Cloudflare の HTML の 502・503 などを含む
    return "internal_error";
  }
  return undefined;
}

// url が API の origin（NEXT_PUBLIC_API_URL）と同じか。既定値は orval.config.ts と同じ開発用の URL。
function isApiUrl(url: string): boolean {
  const apiBase = process.env.NEXT_PUBLIC_API_URL || "http://localhost:8080";
  try {
    return new URL(url).origin === new URL(apiBase).origin;
  } catch {
    return false;
  }
}

export async function customFetch<T>(
  url: string,
  options: RequestInit = {},
): Promise<T> {
  // 呼び出し側の signal（画面遷移などでの中断）と既定のタイムアウトの、どちらかで止まるようにする。
  // トークンの取得から本文の読み取りまで、すべてこの signal に従う。
  const timeout = AbortSignal.timeout(DEFAULT_TIMEOUT_MS);
  const signal = options.signal
    ? AbortSignal.any([options.signal, timeout])
    : timeout;

  const headers = new Headers(options.headers);
  let token: string | undefined;
  try {
    // Bearer は API の URL にだけ付ける。別のホスト（署名付き URL など）へ送らない。
    token = isApiUrl(url)
      ? await raceWithSignal(getAccessToken(), signal)
      : undefined;
  } catch {
    if (signal.aborted) {
      throw abortOutcome(options.signal);
    }
    // 設定の欠落などで認証の準備ができない。元の例外（環境変数の名前を含む）は出さない。
    throw new ApiClientError("internal_error");
  }
  if (token) {
    headers.set("Authorization", `Bearer ${token}`);
  }

  let res: Response;
  try {
    res = await fetch(url, { ...options, headers, signal });
  } catch {
    if (signal.aborted) {
      throw abortOutcome(options.signal);
    }
    // 通信の失敗。元の例外は出さない。
    throw new ApiClientError("network_error");
  }

  if (NO_BODY_STATUSES.includes(res.status)) {
    const response: unknown = {
      data: undefined,
      status: res.status,
      headers: res.headers,
    };
    return response as T;
  }

  let text: string;
  try {
    text = await res.text();
  } catch {
    if (signal.aborted) {
      throw abortOutcome(options.signal);
    }
    throw new ApiClientError("network_error", res.status);
  }
  const parsed = text === "" ? undefined : parseJson(text);

  if (!res.ok) {
    // detail・errors は捨て、code だけを残す。
    const body = {
      code:
        isRecord(parsed) && typeof parsed.code === "string"
          ? parsed.code
          : fallbackCode(res.status),
    };
    const response: unknown = {
      data: body,
      status: res.status,
      headers: res.headers,
    };
    return response as T;
  }

  if (!isRecord(parsed) && !Array.isArray(parsed)) {
    // 2xx なのに本文が空、または JSON として読めない・null などの応答は想定外。
    // 本文は出さずに内部エラーとして投げる。
    throw new ApiClientError("internal_error", res.status);
  }

  const response: unknown = {
    data: parsed,
    status: res.status,
    headers: res.headers,
  };
  return response as T;
}
