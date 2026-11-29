import { beforeEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api/client";
import { reportDrop } from "@/lib/api/generated/drops/drops";
import {
  ALREADY_REPORTED_MESSAGE,
  checkReportForm,
  detailError,
  REPORT_DETAIL_MAX_LENGTH,
  REPORT_FAILED_MESSAGE,
  REPORTED_MESSAGE,
  reportDropAt,
  reportResult,
} from "./report";

vi.mock("@/lib/api/generated/drops/drops", () => ({
  reportDrop: vi.fn(),
}));

// ID と補足はダミー値だけを使う。
const ID = "00000000-0000-4000-8000-00000000000a";

describe("checkReportForm", () => {
  it("理由を選ぶまでは押せない", () => {
    expect(checkReportForm({ reason: null, detail: "" })).toEqual({
      kind: "no_reason",
    });
  });

  it("理由を選べば、補足がなくても送れる", () => {
    expect(checkReportForm({ reason: "spam", detail: "" })).toEqual({
      kind: "ready",
    });
  });

  it("補足は 500 字まで。501 字からは理由を選んでいても押せない", () => {
    expect(
      checkReportForm({
        reason: "other",
        detail: "あ".repeat(REPORT_DETAIL_MAX_LENGTH),
      }),
    ).toEqual({ kind: "ready" });
    const check = checkReportForm({
      reason: "other",
      detail: "あ".repeat(REPORT_DETAIL_MAX_LENGTH + 2),
    });
    expect(check).toEqual({ kind: "too_long", over: 2 });
    expect(detailError(check)).toBe("2字多いです。500字以内にしてください");
  });

  it("絵文字は 1 字と数える（サーバーと同じくコードポイントで数える）", () => {
    expect(
      checkReportForm({
        reason: "other",
        detail: "😀".repeat(REPORT_DETAIL_MAX_LENGTH),
      }),
    ).toEqual({ kind: "ready" });
  });

  it("長すぎなければ、欄の下の文言は出さない", () => {
    expect(detailError({ kind: "no_reason" })).toBeNull();
    expect(detailError({ kind: "ready" })).toBeNull();
  });
});

describe("reportDropAt", () => {
  const signal = new AbortController().signal;
  beforeEach(() => {
    vi.mocked(reportDrop).mockReset();
  });

  it("204 なら成功", async () => {
    vi.mocked(reportDrop).mockResolvedValue({
      status: 204,
      data: undefined,
    } as never);
    await expect(reportDropAt(ID, "spam", "補足", signal)).resolves.toEqual({
      ok: true,
    });
    expect(reportDrop).toHaveBeenCalledWith(
      ID,
      { reason: "spam", detail: "補足" },
      { signal },
    );
  });

  it("補足が空・空白だけなら送らない", async () => {
    vi.mocked(reportDrop).mockResolvedValue({
      status: 204,
      data: undefined,
    } as never);
    await reportDropAt(ID, "other", "  \n", signal);
    expect(reportDrop).toHaveBeenCalledWith(
      ID,
      { reason: "other" },
      { signal },
    );
  });

  it("エラーの応答は code を返す", async () => {
    vi.mocked(reportDrop).mockResolvedValue({
      status: 409,
      data: { code: "already_reported" },
    } as never);
    await expect(reportDropAt(ID, "spam", "", signal)).resolves.toEqual({
      ok: false,
      code: "already_reported",
    });
  });

  it("例外は投げずに失敗として返す", async () => {
    vi.mocked(reportDrop).mockRejectedValue(
      new ApiClientError("network_error"),
    );
    await expect(reportDropAt(ID, "spam", "", signal)).resolves.toEqual({
      ok: false,
      code: "network_error",
    });
    vi.mocked(reportDrop).mockRejectedValue(new Error("x"));
    await expect(reportDropAt(ID, "spam", "", signal)).resolves.toEqual({
      ok: false,
      code: undefined,
    });
  });

  it("uuid でない ID は送らない", async () => {
    await expect(reportDropAt("../me", "spam", "", signal)).resolves.toEqual({
      ok: false,
      code: "not_found",
    });
    expect(reportDrop).not.toHaveBeenCalled();
  });
});

describe("reportResult", () => {
  it("成功と 409 already_reported は、どちらも通報済みにする", () => {
    expect(reportResult({ ok: true })).toEqual({
      kind: "reported",
      message: REPORTED_MESSAGE,
    });
    expect(reportResult({ ok: false, code: "already_reported" })).toEqual({
      kind: "reported",
      message: ALREADY_REPORTED_MESSAGE,
    });
    expect(ALREADY_REPORTED_MESSAGE).toBe("このDropはもう通報しています");
  });

  it("401 はログイン、同意・ニックネームがなければ A4", () => {
    expect(reportResult({ ok: false, code: "unauthorized" })).toEqual({
      kind: "login",
    });
    expect(reportResult({ ok: false, code: "guidelines_required" })).toEqual({
      kind: "onboarding",
    });
  });

  it("404 は溶けた", () => {
    expect(reportResult({ ok: false, code: "not_found" })).toEqual({
      kind: "gone",
    });
  });

  it("403 suspended は押せなくする", () => {
    expect(reportResult({ ok: false, code: "suspended" })).toEqual({
      kind: "blocked",
      message: "この操作はできません",
    });
  });

  it("通信の失敗・429・500 などは、もう一度押せる", () => {
    for (const code of [
      "network_error",
      "rate_limited",
      "internal_error",
      "invalid_request",
      undefined,
    ]) {
      expect(reportResult({ ok: false, code })).toEqual({
        kind: "retry",
        message: REPORT_FAILED_MESSAGE,
      });
    }
  });
});
