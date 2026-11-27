import { beforeEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api/client";
import { listMyCatches } from "@/lib/api/generated/me/me";
import type { DropListItem } from "./list";
import { fetchMyCatches } from "./picked";

vi.mock("@/lib/api/generated/me/me", () => ({
  listMyCatches: vi.fn(),
}));

// 座標・ID・中身はダミー値だけを使う。
const signal = new AbortController().signal;
const items: DropListItem[] = [
  {
    id: "00000000-0000-4000-8000-00000000000a",
    expires_at: "2026-01-01T03:00:00Z",
    display_name: "なまえ",
    preview: { text: "あ", has_image: false, has_audio: false },
    display_position: { lat: 0, lng: 0 },
    in_range: true,
  },
];

describe("fetchMyCatches", () => {
  beforeEach(() => {
    vi.mocked(listMyCatches).mockReset();
  });

  it("位置を渡すと、lat・lng・accuracy_m を付けて GET し、200 なら一覧を返す", async () => {
    vi.mocked(listMyCatches).mockResolvedValue({
      status: 200,
      data: { items },
      headers: new Headers(),
    });
    expect(
      await fetchMyCatches({ lat: 1, lng: 2, accuracyM: 3 }, signal),
    ).toEqual({ ok: true, items });
    expect(listMyCatches).toHaveBeenCalledWith(
      { lat: 1, lng: 2, accuracy_m: 3 },
      { signal },
    );
  });

  it("位置がなければ、クエリを付けずに GET する", async () => {
    vi.mocked(listMyCatches).mockResolvedValue({
      status: 200,
      data: { items: [] },
      headers: new Headers(),
    });
    await fetchMyCatches(null, signal);
    expect(listMyCatches).toHaveBeenCalledWith(undefined, { signal });
  });

  it("失敗は code を返す。例外も投げずに失敗として返す", async () => {
    vi.mocked(listMyCatches).mockResolvedValueOnce({
      status: 500,
      data: { code: "internal_error", title: "", status: 500 },
      headers: new Headers(),
    } as never);
    expect(await fetchMyCatches(null, signal)).toEqual({
      ok: false,
      code: "internal_error",
    });
    vi.mocked(listMyCatches).mockRejectedValueOnce(
      new ApiClientError("network_error"),
    );
    expect(await fetchMyCatches(null, signal)).toEqual({
      ok: false,
      code: "network_error",
    });
  });
});
