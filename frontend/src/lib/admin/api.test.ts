import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api/client";
import { listReports } from "@/lib/api/generated/admin/admin";
import { fetchReports } from "./api";

vi.mock("@/lib/api/generated/admin/admin", () => ({
  listReports: vi.fn(),
}));

describe("fetchReports", () => {
  const signal = new AbortController().signal;

  afterEach(() => {
    vi.clearAllMocks();
  });

  it("状態を付けて読み、一覧を返す", async () => {
    vi.mocked(listReports).mockResolvedValue({
      status: 200,
      data: { items: [] },
      headers: new Headers(),
    });

    await expect(fetchReports("open", signal)).resolves.toEqual({
      ok: true,
      items: [],
    });
    expect(listReports).toHaveBeenCalledWith({ status: "open" }, { signal });
  });

  it("すべてのときは状態を付けない", async () => {
    vi.mocked(listReports).mockResolvedValue({
      status: 200,
      data: { items: [] },
      headers: new Headers(),
    });

    await fetchReports(undefined, signal);
    expect(listReports).toHaveBeenCalledWith({}, { signal });
  });

  it("エラーの応答は code を返す", async () => {
    vi.mocked(listReports).mockResolvedValue({
      status: 403,
      data: { code: "forbidden" },
      headers: new Headers(),
    } as never);

    await expect(fetchReports("open", signal)).resolves.toEqual({
      ok: false,
      code: "forbidden",
    });
  });

  it("例外も失敗として返す", async () => {
    vi.mocked(listReports).mockRejectedValue(
      new ApiClientError("network_error"),
    );
    await expect(fetchReports("open", signal)).resolves.toEqual({
      ok: false,
      code: "network_error",
    });

    vi.mocked(listReports).mockRejectedValue(new Error("x"));
    await expect(fetchReports("open", signal)).resolves.toEqual({
      ok: false,
      code: undefined,
    });
  });
});
