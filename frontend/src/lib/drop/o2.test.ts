import { beforeEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api/client";
import { sendO2 } from "@/lib/api/generated/drops/drops";
import { o2ButtonState, o2Failure, sendO2At, tankMinutesLeft } from "./o2";

vi.mock("@/lib/api/generated/drops/drops", () => ({
  sendO2: vi.fn(),
}));

// 座標・ID はダミー値だけを使う。
const ID = "00000000-0000-4000-8000-00000000000a";
const position = { lat: 0, lng: 0, accuracyM: 10 };
const signal = new AbortController().signal;
const NOW = Date.parse("2026-01-01T00:00:00Z");
const full = { ready: true, ready_at: null };
const at = (ms: number) => ({
  ready: false,
  ready_at: new Date(NOW + ms).toISOString(),
});

describe("o2ButtonState", () => {
  it("25m 以内でタンクが満タンなら押せる", () => {
    expect(
      o2ButtonState({ block: null, near: true, tank: full, nowMs: NOW }),
    ).toEqual({ kind: "ready" });
  });

  it("タンクを読めていなければ押せる（判定はサーバーに任せる）", () => {
    expect(
      o2ButtonState({ block: null, near: true, tank: null, nowMs: NOW }),
    ).toEqual({ kind: "ready" });
  });

  it("タンクが満タンでなければ、あと何分かを出す", () => {
    expect(
      o2ButtonState({
        block: null,
        near: true,
        tank: at(11 * 60_000 + 1),
        nowMs: NOW,
      }),
    ).toEqual({
      kind: "disabled",
      reason: "タンクが満タンになると送れます（あと12分）",
    });
  });

  it("満タンの時刻を過ぎていれば、ready が false でも押せる", () => {
    expect(
      o2ButtonState({ block: null, near: true, tank: at(-1), nowMs: NOW }),
    ).toEqual({ kind: "ready" });
  });

  it("遠ければ、タンクより先に遠いことを出す", () => {
    expect(
      o2ButtonState({
        block: null,
        near: false,
        tank: at(60_000),
        nowMs: NOW,
      }),
    ).toEqual({ kind: "disabled", reason: "近くに行くと送れます" });
  });

  it("近いか分からなければ押せない", () => {
    expect(
      o2ButtonState({ block: null, near: null, tank: full, nowMs: NOW }),
    ).toEqual({ kind: "disabled", reason: "近くに行くと送れます" });
  });

  it("誤差が上限を超えていれば、表の文言を出す", () => {
    expect(
      o2ButtonState({
        block: { kind: "low_accuracy", accuracyM: 80 },
        near: true,
        tank: full,
        nowMs: NOW,
      }),
    ).toEqual({
      kind: "disabled",
      reason: "位置がはっきりしません。窓際か屋外で試してください",
    });
  });

  it("ほかの位置の問題は、遠さより先に、O2 の言い方で出す", () => {
    expect(
      o2ButtonState({
        block: { kind: "out_of_campus" },
        near: false,
        tank: full,
        nowMs: NOW,
      }),
    ).toEqual({
      kind: "disabled",
      reason: "キャンパスの中に入ると、O2を送れるようになります",
    });
    expect(
      o2ButtonState({
        block: { kind: "offline" },
        near: true,
        tank: full,
        nowMs: NOW,
      }),
    ).toEqual({
      kind: "disabled",
      reason: "つながると、O2を送れるようになります",
    });
  });
});

describe("tankMinutesLeft", () => {
  it("切り上げ、最小は 1 分", () => {
    expect(tankMinutesLeft(at(60_000), NOW)).toBe(1);
    expect(tankMinutesLeft(at(60_001), NOW)).toBe(2);
    expect(tankMinutesLeft(at(1), NOW)).toBe(1);
  });

  it("満タン・時刻を過ぎた・読めない時刻なら 0", () => {
    expect(tankMinutesLeft(full, NOW)).toBe(0);
    expect(tankMinutesLeft(at(0), NOW)).toBe(0);
    expect(tankMinutesLeft({ ready: false, ready_at: "x" }, NOW)).toBe(0);
  });
});

describe("sendO2At", () => {
  beforeEach(() => {
    vi.mocked(sendO2).mockReset();
  });

  it("現在地を付けて POST し、200 なら寿命とタンクを返す", async () => {
    const result = {
      expires_at: "2026-01-02T03:00:00Z",
      o2: { ready: false, ready_at: "2026-01-01T01:00:00Z" },
    };
    vi.mocked(sendO2).mockResolvedValue({
      status: 200,
      data: result,
      headers: new Headers(),
    });
    await expect(sendO2At(ID, position, signal)).resolves.toEqual({
      ok: true,
      result,
    });
    expect(sendO2).toHaveBeenCalledWith(
      ID,
      { position: { lat: 0, lng: 0, accuracy_m: 10 } },
      { signal },
    );
  });

  it("失敗の応答は code だけを返す", async () => {
    vi.mocked(sendO2).mockResolvedValue({
      status: 409,
      data: { code: "tank_not_full", title: "t", status: 409 },
      headers: new Headers(),
    } as Awaited<ReturnType<typeof sendO2>>);
    await expect(sendO2At(ID, position, signal)).resolves.toEqual({
      ok: false,
      code: "tank_not_full",
    });
  });

  it("例外は投げず、ApiClientError なら code を返す", async () => {
    vi.mocked(sendO2).mockRejectedValue(new ApiClientError("network_error"));
    await expect(sendO2At(ID, position, signal)).resolves.toEqual({
      ok: false,
      code: "network_error",
    });
    vi.mocked(sendO2).mockRejectedValue(new Error("x"));
    await expect(sendO2At(ID, position, signal)).resolves.toEqual({
      ok: false,
      code: undefined,
    });
  });

  it("uuid の形でない ID は送らない", async () => {
    await expect(sendO2At("../me", position, signal)).resolves.toEqual({
      ok: false,
      code: "not_found",
    });
    expect(sendO2).not.toHaveBeenCalled();
  });
});

describe("o2Failure", () => {
  it("認証・同意・溶けたを振り分ける", () => {
    expect(o2Failure("unauthorized")).toEqual({ kind: "login" });
    expect(o2Failure("guidelines_required")).toEqual({ kind: "onboarding" });
    expect(o2Failure("nickname_required")).toEqual({ kind: "onboarding" });
    expect(o2Failure("not_found")).toEqual({ kind: "gone" });
  });

  it("タンクが満タンでなければ、文言を出してタンクを読み直す", () => {
    expect(o2Failure("tank_not_full")).toEqual({
      kind: "message",
      message: "タンクが満タンになると送れます",
      refreshTank: true,
    });
  });

  it("遠いときは、送るときの文言だけを出す", () => {
    expect(o2Failure("out_of_range")).toEqual({
      kind: "message",
      message: "近くに行くと送れます",
      refreshTank: false,
    });
  });

  it("ほかは code の文言を出す", () => {
    expect(o2Failure("position_rejected")).toEqual({
      kind: "message",
      message: "位置がはっきりしません。少し待ってから試してください",
      refreshTank: false,
    });
    expect(o2Failure(undefined)).toEqual({
      kind: "message",
      message: "エラーが起きました。少し待ってから試してください",
      refreshTank: false,
    });
  });
});
