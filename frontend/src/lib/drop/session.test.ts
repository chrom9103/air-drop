import { describe, expect, it, vi } from "vitest";
import type { DropOutcome, DropView } from "./api";
import { createDropSession, type DropSessionDeps } from "./session";

// 座標・ID・中身はダミー値だけを使う。
const A = "00000000-0000-4000-8000-00000000000a";
const B = "00000000-0000-4000-8000-00000000000b";
const position = { lat: 0, lng: 0, accuracyM: 10 };
const drop: DropView = {
  id: A,
  body_text: "あ",
  image_url: null,
  audio_url: null,
  audio_duration_ms: null,
  expires_at: "2026-01-02T00:00:00Z",
  display_name: "なまえ",
  is_mine: false,
  is_reported: false,
};

// 応答を、テストから好きな時に返せるようにする。
function deferred() {
  let resolve!: (v: DropOutcome) => void;
  const promise = new Promise<DropOutcome>((r) => {
    resolve = r;
  });
  return { promise, resolve };
}

function setup() {
  const catches: ReturnType<typeof deferred>[] = [];
  const fetches: ReturnType<typeof deferred>[] = [];
  const signals: AbortSignal[] = [];
  const deps: DropSessionDeps = {
    catchDrop: vi.fn((_id, _pos, signal) => {
      signals.push(signal);
      const d = deferred();
      catches.push(d);
      return d.promise;
    }),
    fetchDrop: vi.fn((_id, signal) => {
      signals.push(signal);
      const d = deferred();
      fetches.push(d);
      return d.promise;
    }),
    onLoginRequired: vi.fn(),
    onOnboardingRequired: vi.fn(),
  };
  const session = createDropSession(deps);
  return { session, deps, catches, fetches, signals };
}

// 応答のあとの then を流す。
const flush = () => new Promise((r) => setTimeout(r, 0));

describe("createDropSession", () => {
  it("拾える粒は、拾っている途中を経て、拾った直後の中身になる", async () => {
    const t = setup();
    t.session.start(A, { kind: "catch" }, position);
    expect(t.session.getSnapshot()?.phase).toEqual({ kind: "catching" });
    t.catches[0].resolve({ ok: true, drop });
    await flush();
    expect(t.session.getSnapshot()).toEqual({
      id: A,
      phase: { kind: "content", drop, justCaught: true },
    });
  });

  it("遠い粒は GET で確かめ、200 なら中身、404 なら B2", async () => {
    const t = setup();
    t.session.start(A, { kind: "fetch", notCaught: "far" }, position);
    expect(t.session.getSnapshot()?.phase).toEqual({ kind: "checking" });
    t.fetches[0].resolve({ ok: false, code: "not_found" });
    await flush();
    expect(t.session.getSnapshot()?.phase).toEqual({
      kind: "not_caught",
      view: "far",
    });

    t.session.start(B, { kind: "fetch", notCaught: "far" }, position);
    t.fetches[1].resolve({ ok: true, drop });
    await flush();
    expect(t.session.getSnapshot()?.phase).toEqual({
      kind: "content",
      drop,
      justCaught: false,
    });
  });

  it("一覧にない粒が 404 なら、溶けた状態にする", async () => {
    const t = setup();
    t.session.start(A, { kind: "fetch", notCaught: "gone" }, null);
    t.fetches[0].resolve({ ok: false, code: "not_found" });
    await flush();
    expect(t.session.getSnapshot()?.phase).toEqual({ kind: "gone" });
  });

  it("サーバーでは遠かった（out_of_range）なら、B2 に切り替えて文言を出す", async () => {
    const t = setup();
    t.session.start(A, { kind: "catch" }, position);
    t.catches[0].resolve({ ok: false, code: "out_of_range" });
    await flush();
    expect(t.session.getSnapshot()?.phase).toEqual({
      kind: "not_caught",
      view: "far",
      message: "近くに行くと拾えます",
    });
  });

  it("位置の確認で断られたら、理由の状態にして、もう一度拾えるようにする", async () => {
    const t = setup();
    t.session.start(A, { kind: "catch" }, position);
    t.catches[0].resolve({ ok: false, code: "low_accuracy" });
    await flush();
    expect(t.session.getSnapshot()?.phase).toMatchObject({
      kind: "not_caught",
      view: "blocked",
    });
    t.session.catchNow(position);
    expect(t.session.getSnapshot()?.phase).toEqual({ kind: "catching" });
  });

  it("通信の失敗は「もう一度試す」で同じ操作をやり直す", async () => {
    const t = setup();
    t.session.start(A, { kind: "catch" }, position);
    t.catches[0].resolve({ ok: false, code: "network_error" });
    await flush();
    expect(t.session.getSnapshot()?.phase).toMatchObject({
      kind: "failed",
      retry: "catch",
    });
    t.session.retry(position);
    expect(t.deps.catchDrop).toHaveBeenCalledTimes(2);
  });

  it("401 はログインへ、403 は A4 へ", async () => {
    const t = setup();
    t.session.start(A, { kind: "catch" }, position);
    t.catches[0].resolve({ ok: false, code: "unauthorized" });
    await flush();
    expect(t.deps.onLoginRequired).toHaveBeenCalledOnce();

    t.session.start(B, { kind: "fetch", notCaught: "far" }, position);
    t.fetches[0].resolve({ ok: false, code: "guidelines_required" });
    await flush();
    expect(t.deps.onOnboardingRequired).toHaveBeenCalledOnce();
  });

  it("401・403 のときは、状態を消してから呼ぶ（A4 から戻ったときに始め直せるように）", async () => {
    const t = setup();
    let snapshotWhenCalled: unknown = "not called";
    vi.mocked(t.deps.onOnboardingRequired).mockImplementation(() => {
      snapshotWhenCalled = t.session.getSnapshot();
    });
    t.session.start(A, { kind: "catch" }, position);
    t.catches[0].resolve({ ok: false, code: "guidelines_required" });
    await flush();
    expect(snapshotWhenCalled).toBeNull();
    expect(t.session.getSnapshot()).toBeNull();
  });

  it("ログインに戻るときは、前の中身を残さない", async () => {
    const t = setup();
    t.session.start(A, { kind: "fetch", notCaught: "far" }, position);
    t.fetches[0].resolve({ ok: true, drop });
    await flush();
    t.session.refresh();
    t.fetches[1].resolve({ ok: false, code: "unauthorized" });
    await flush();
    expect(t.deps.onLoginRequired).toHaveBeenCalledOnce();
    expect(t.session.getSnapshot()).toBeNull();
  });

  it("別の粒に切り替えたら、前の通信を中断し、結果を捨てる", async () => {
    const t = setup();
    t.session.start(A, { kind: "catch" }, position);
    t.session.start(B, { kind: "fetch", notCaught: "far" }, position);
    expect(t.signals[0].aborted).toBe(true);
    t.catches[0].resolve({ ok: true, drop });
    await flush();
    expect(t.session.getSnapshot()).toEqual({
      id: B,
      phase: { kind: "checking" },
    });
  });

  it("読み直しは、読んでいる間も失敗しても、いまの中身のまま", async () => {
    const t = setup();
    t.session.start(A, { kind: "fetch", notCaught: "far" }, position);
    t.fetches[0].resolve({ ok: true, drop });
    await flush();
    t.session.refresh();
    expect(t.session.getSnapshot()?.phase.kind).toBe("content");
    t.fetches[1].resolve({ ok: false, code: "network_error" });
    await flush();
    expect(t.session.getSnapshot()?.phase.kind).toBe("content");
  });

  it("読み直しで 404 なら、溶けた状態にする", async () => {
    const t = setup();
    t.session.start(A, { kind: "fetch", notCaught: "far" }, position);
    t.fetches[0].resolve({ ok: true, drop });
    await flush();
    t.session.refresh();
    t.fetches[1].resolve({ ok: false, code: "not_found" });
    await flush();
    expect(t.session.getSnapshot()?.phase).toEqual({ kind: "gone" });
  });

  it("開いている途中で寿命が尽きたら、溶けた状態にする", async () => {
    const t = setup();
    t.session.start(A, { kind: "fetch", notCaught: "far" }, position);
    t.fetches[0].resolve({ ok: true, drop });
    await flush();
    t.session.expire();
    expect(t.session.getSnapshot()?.phase).toEqual({ kind: "gone" });
  });

  it("O2 を送って寿命が延びたら、開いている中身の寿命を書き換える", async () => {
    const t = setup();
    t.session.start(A, { kind: "fetch", notCaught: "far" }, position);
    t.fetches[0].resolve({ ok: true, drop });
    await flush();
    t.session.extend(A, "2026-01-02T03:00:00Z");
    expect(t.session.getSnapshot()?.phase).toEqual({
      kind: "content",
      drop: { ...drop, expires_at: "2026-01-02T03:00:00Z" },
      justCaught: false,
    });
  });

  it("別の Drop や中身でない状態では、寿命を書き換えない", async () => {
    const t = setup();
    t.session.start(A, { kind: "fetch", notCaught: "far" }, position);
    t.session.extend(A, "2026-01-02T03:00:00Z");
    expect(t.session.getSnapshot()?.phase).toEqual({ kind: "checking" });
    t.fetches[0].resolve({ ok: true, drop });
    await flush();
    t.session.extend(B, "2026-01-02T03:00:00Z");
    expect(t.session.getSnapshot()?.phase).toEqual({
      kind: "content",
      drop,
      justCaught: false,
    });
  });

  it("通報したら、開いている中身を通報済みにする。別の Drop では書き換えない", async () => {
    const t = setup();
    t.session.start(A, { kind: "fetch", notCaught: "far" }, position);
    t.session.markReported(A);
    expect(t.session.getSnapshot()?.phase).toEqual({ kind: "checking" });
    t.fetches[0].resolve({ ok: true, drop });
    await flush();
    t.session.markReported(B);
    expect(t.session.getSnapshot()?.phase).toEqual({
      kind: "content",
      drop,
      justCaught: false,
    });
    t.session.markReported(A);
    expect(t.session.getSnapshot()?.phase).toEqual({
      kind: "content",
      drop: { ...drop, is_reported: true },
      justCaught: false,
    });
  });

  it("閉じたら通信を中断して、状態を消す", () => {
    const t = setup();
    const listener = vi.fn();
    t.session.subscribe(listener);
    t.session.start(A, { kind: "catch" }, position);
    t.session.reset();
    expect(t.signals[0].aborted).toBe(true);
    expect(t.session.getSnapshot()).toBeNull();
    expect(listener).toHaveBeenCalled();
  });
});
