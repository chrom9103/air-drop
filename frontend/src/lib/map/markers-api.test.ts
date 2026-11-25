import { beforeEach, describe, expect, it, vi } from "vitest";
import { createClient } from "@/lib/supabase/client";
import { fetchDropMarkers } from "./markers-api";

vi.mock("@/lib/supabase/client", () => ({
  createClient: vi.fn(),
}));

// 座標と ID はダミー値だけを使う。
const A = "00000000-0000-4000-8000-00000000000a";

// supabase-js の from(...).select(...).abortSignal(...) をまねる（await すると結果になる）。
function mockQuery(result: unknown) {
  const promise =
    result instanceof Error ? Promise.reject(result) : Promise.resolve(result);
  const query = {
    select: vi.fn(() => query),
    abortSignal: vi.fn(() => promise),
  };
  const from = vi.fn(() => query);
  vi.mocked(createClient).mockReturnValue({ from } as never);
  return { from, query };
}

describe("fetchDropMarkers", () => {
  const signal = new AbortController().signal;

  beforeEach(() => {
    vi.clearAllMocks();
  });

  it("drop_markers の 4 つの列を読み、粒に変える", async () => {
    const { from, query } = mockQuery({
      data: [
        { drop_id: A, lat: 1, lng: 2, expires_at: "2026-01-01T00:00:00Z" },
      ],
      error: null,
    });
    await expect(fetchDropMarkers(signal)).resolves.toEqual([
      { id: A, lat: 1, lng: 2, expiresAt: Date.parse("2026-01-01T00:00:00Z") },
    ]);
    expect(from).toHaveBeenCalledWith("drop_markers");
    expect(query.select).toHaveBeenCalledWith("drop_id, lat, lng, expires_at");
    expect(query.abortSignal).toHaveBeenCalledWith(signal);
  });

  it("形の合わない行は捨てる", async () => {
    mockQuery({
      data: [
        { drop_id: "x", lat: 1, lng: 2, expires_at: "2026-01-01T00:00:00Z" },
      ],
      error: null,
    });
    await expect(fetchDropMarkers(signal)).resolves.toEqual([]);
  });

  it("エラーが返れば null", async () => {
    mockQuery({ data: null, error: { message: "x" } });
    await expect(fetchDropMarkers(signal)).resolves.toBeNull();
  });

  it("例外が出ても投げずに null", async () => {
    mockQuery(new Error("x"));
    await expect(fetchDropMarkers(signal)).resolves.toBeNull();
  });
});
