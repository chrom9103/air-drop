import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api/client";
import {
  deleteDropAsAdmin,
  resolveReport,
} from "@/lib/api/generated/admin/admin";
import type { AdminDrop, AdminReportItem } from "@/lib/api/generated/models";
import {
  actionFailure,
  actionLabel,
  autoHiddenMessage,
  busyLabel,
  deleteTargetLabel,
  doneMessage,
  removeFromList,
  runAdminAction,
  successScope,
} from "./actions";

vi.mock("@/lib/api/generated/admin/admin", () => ({
  resolveReport: vi.fn(),
  deleteDropAsAdmin: vi.fn(),
}));

const DROP_A = "00000000-0000-4000-8000-00000000000a";
const DROP_B = "00000000-0000-4000-8000-00000000000b";

function drop(overrides: Partial<AdminDrop> = {}): AdminDrop {
  return {
    id: DROP_A,
    display_name: "ひかり",
    body_text: "本文",
    image_url: null,
    audio_url: null,
    status: "active",
    report_count: 2,
    ...overrides,
  };
}

function item(id: number, d: AdminDrop = drop()): AdminReportItem {
  return {
    id,
    reason: "spam",
    detail: null,
    created_at: "2026-11-29T12:40:00Z",
    drop: d,
  };
}

const headers = new Headers();

describe("runAdminAction", () => {
  afterEach(() => {
    vi.clearAllMocks();
  });

  it("非表示・問題なしは通報に対応する", async () => {
    vi.mocked(resolveReport).mockResolvedValue({
      status: 204,
      data: undefined,
      headers,
    });
    await expect(runAdminAction("hide", item(42))).resolves.toEqual({
      ok: true,
    });
    expect(resolveReport).toHaveBeenCalledWith(42, { action: "hide" });

    await runAdminAction("dismiss", item(7));
    expect(resolveReport).toHaveBeenCalledWith(7, { action: "dismiss" });
  });

  it("削除はDropを消す", async () => {
    vi.mocked(deleteDropAsAdmin).mockResolvedValue({
      status: 204,
      data: undefined,
      headers,
    });
    await expect(runAdminAction("delete", item(1))).resolves.toEqual({
      ok: true,
    });
    expect(deleteDropAsAdmin).toHaveBeenCalledWith(DROP_A);
  });

  it("Drop の ID が uuid でなければ送らない", async () => {
    await expect(
      runAdminAction("delete", item(1, drop({ id: "../x" }))),
    ).resolves.toEqual({ ok: false, code: "not_found" });
    expect(deleteDropAsAdmin).not.toHaveBeenCalled();
  });

  it("エラーの応答と例外は code で返す", async () => {
    vi.mocked(resolveReport).mockResolvedValue({
      status: 409,
      data: { code: "already_resolved" },
      headers,
    } as never);
    await expect(runAdminAction("hide", item(1))).resolves.toEqual({
      ok: false,
      code: "already_resolved",
    });

    vi.mocked(deleteDropAsAdmin).mockRejectedValue(
      new ApiClientError("network_error"),
    );
    await expect(runAdminAction("delete", item(1))).resolves.toEqual({
      ok: false,
      code: "network_error",
    });

    vi.mocked(resolveReport).mockRejectedValue(new Error("x"));
    await expect(runAdminAction("dismiss", item(1))).resolves.toEqual({
      ok: false,
      code: undefined,
    });
  });
});

describe("文言", () => {
  it("自動で非表示のときはボタンの文言を変える", () => {
    const auto = drop({ status: "hidden", report_count: 3 });
    expect(actionLabel("hide", drop())).toBe("非表示にする");
    expect(actionLabel("dismiss", drop())).toBe("問題なし");
    expect(actionLabel("hide", auto)).toBe("非表示のままにする");
    expect(actionLabel("dismiss", auto)).toBe("問題なし・戻す");
    expect(actionLabel("delete", auto)).toBe("このDropを削除");
    expect(autoHiddenMessage(auto)).toBe(
      "通報が 3 件になり、自動で隠れています。「問題なし・戻す」で地図に戻ります",
    );
  });

  it("送っている間と、できたときの文言", () => {
    expect(busyLabel("hide")).toBe("非表示にしています…");
    expect(busyLabel("delete")).toBe("削除しています…");
    expect(doneMessage("dismiss")).toBe("問題なしにしました");
    expect(doneMessage("delete")).toBe("削除しました");
  });

  it("削除の確かめに表示名と中身を出す", () => {
    expect(deleteTargetLabel(drop({ body_text: "噴水の\n前で" }))).toBe(
      "ひかり・噴水の 前で",
    );
    expect(
      deleteTargetLabel(
        drop({
          body_text: null,
          image_url: "https://example.com/i",
          audio_url: "https://example.com/a",
        }),
      ),
    ).toBe("ひかり・（写真・音声）");
    expect(deleteTargetLabel(drop({ body_text: null }))).toBe("ひかり");
  });
});

describe("successScope・removeFromList", () => {
  const a1 = item(3);
  const b = item(2, drop({ id: DROP_B, report_count: 1 }));
  const a2 = item(1);
  const items = [a1, b, a2];

  it("表示中のDropの問題なしは、その 1 件だけを外して数を減らす", () => {
    expect(successScope("dismiss", a1)).toBe("report");
    const next = removeFromList(items, a1, "report");
    expect(next.map((i) => i.id)).toEqual([2, 1]);
    expect(next[1].drop.report_count).toBe(1);
    expect(next[0].drop.report_count).toBe(1);
  });

  it("非表示・削除・問題なし・戻すは、同じDropの行をまとめて外す", () => {
    const hidden = item(5, drop({ status: "hidden", report_count: 3 }));
    expect(successScope("hide", a1)).toBe("drop");
    expect(successScope("delete", a1)).toBe("drop");
    expect(successScope("dismiss", hidden)).toBe("drop");
    expect(removeFromList(items, a1, "drop").map((i) => i.id)).toEqual([2]);
  });
});

describe("actionFailure", () => {
  it("401・403 はアプリへ戻す", () => {
    expect(actionFailure("unauthorized")).toEqual({ kind: "leave" });
    expect(actionFailure("forbidden")).toEqual({ kind: "leave" });
  });

  it("409 はその行を外して読み直し、404 は同じDropの行を外す", () => {
    expect(actionFailure("already_resolved")).toEqual({
      kind: "removed",
      scope: "report",
      message: "すでに対応されていました",
      reload: true,
    });
    expect(actionFailure("not_found")).toEqual({
      kind: "removed",
      scope: "drop",
      message: "このDropはもうありません",
      reload: false,
    });
  });

  it("そのほかは詳細の中に文言を出す", () => {
    for (const code of ["internal_error", "network_error", undefined]) {
      expect(actionFailure(code)).toEqual({
        kind: "retry",
        message: "できませんでした。少し待ってから試してください",
      });
    }
  });
});
