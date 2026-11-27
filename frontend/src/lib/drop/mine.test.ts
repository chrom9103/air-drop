import { beforeEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api/client";
import { deleteDrop } from "@/lib/api/generated/drops/drops";
import { listMyDrops } from "@/lib/api/generated/me/me";
import type { DropListItem } from "./list";
import { deleteFailure, deleteMyDrop, fetchMyDrops } from "./mine";

vi.mock("@/lib/api/generated/drops/drops", () => ({
  deleteDrop: vi.fn(),
}));
vi.mock("@/lib/api/generated/me/me", () => ({
  listMyDrops: vi.fn(),
}));

// 座標・ID・中身はダミー値だけを使う。
const ID_A = "00000000-0000-4000-8000-00000000000a";
const NOW = Date.parse("2026-01-01T00:00:00Z");
const MIN = 60 * 1000;
const HOUR = 60 * MIN;
const signal = new AbortController().signal;

function item(id: string, expiresAt: number): DropListItem {
  return {
    id,
    expires_at: new Date(expiresAt).toISOString(),
    display_name: "なまえ",
    preview: { text: "あ", has_image: false, has_audio: false },
    display_position: { lat: 0, lng: 0 },
    in_range: null,
  };
}

describe("fetchMyDrops", () => {
  beforeEach(() => {
    vi.mocked(listMyDrops).mockReset();
  });

  it("位置を渡すと、lat・lng・accuracy_m を付けて GET し、200 なら一覧を返す", async () => {
    const items = [item(ID_A, NOW + HOUR)];
    vi.mocked(listMyDrops).mockResolvedValue({
      status: 200,
      data: { items },
      headers: new Headers(),
    });
    const outcome = await fetchMyDrops(
      { lat: 1, lng: 2, accuracyM: 3 },
      signal,
    );
    expect(outcome).toEqual({ ok: true, items });
    expect(listMyDrops).toHaveBeenCalledWith(
      { lat: 1, lng: 2, accuracy_m: 3 },
      { signal },
    );
  });

  it("位置がなければ、クエリを付けずに GET する", async () => {
    vi.mocked(listMyDrops).mockResolvedValue({
      status: 200,
      data: { items: [] },
      headers: new Headers(),
    });
    await fetchMyDrops(null, signal);
    expect(listMyDrops).toHaveBeenCalledWith(undefined, { signal });
  });

  it("失敗は code を返す。例外も投げずに失敗として返す", async () => {
    vi.mocked(listMyDrops).mockResolvedValueOnce({
      status: 500,
      data: { code: "internal_error", title: "", status: 500 },
      headers: new Headers(),
    } as never);
    expect(await fetchMyDrops(null, signal)).toEqual({
      ok: false,
      code: "internal_error",
    });
    vi.mocked(listMyDrops).mockRejectedValueOnce(
      new ApiClientError("network_error"),
    );
    expect(await fetchMyDrops(null, signal)).toEqual({
      ok: false,
      code: "network_error",
    });
    vi.mocked(listMyDrops).mockRejectedValueOnce(new Error("x"));
    expect(await fetchMyDrops(null, signal)).toEqual({
      ok: false,
      code: undefined,
    });
  });
});

describe("deleteMyDrop", () => {
  beforeEach(() => {
    vi.mocked(deleteDrop).mockReset();
  });

  it("204 なら成功", async () => {
    vi.mocked(deleteDrop).mockResolvedValue({
      status: 204,
      data: undefined,
      headers: new Headers(),
    });
    expect(await deleteMyDrop(ID_A)).toEqual({ ok: true });
    expect(deleteDrop).toHaveBeenCalledWith(ID_A);
  });

  it("失敗は code を返す", async () => {
    vi.mocked(deleteDrop).mockResolvedValue({
      status: 403,
      data: { code: "forbidden", title: "", status: 403 },
      headers: new Headers(),
    } as never);
    expect(await deleteMyDrop(ID_A)).toEqual({ ok: false, code: "forbidden" });
  });

  it("uuid の形でない ID は送らない", async () => {
    expect(await deleteMyDrop("../me")).toEqual({
      ok: false,
      code: "not_found",
    });
    expect(deleteDrop).not.toHaveBeenCalled();
  });
});

describe("deleteFailure", () => {
  it("403 forbidden と 404 は、溶けたとして行を消す", () => {
    expect(deleteFailure("forbidden")).toEqual({
      kind: "gone",
      message: "このDropは空気に溶けました",
    });
    expect(deleteFailure("not_found").kind).toBe("gone");
  });

  it("401 はログイン、同意やニックネームがなければ A4", () => {
    expect(deleteFailure("unauthorized").kind).toBe("login");
    expect(deleteFailure("guidelines_required").kind).toBe("onboarding");
  });

  it("そのほかは、行の下に文言を出す", () => {
    expect(deleteFailure("rate_limited")).toEqual({
      kind: "retry",
      message: "削除できませんでした。少し待ってから試してください",
    });
    expect(deleteFailure(undefined).kind).toBe("retry");
  });
});
