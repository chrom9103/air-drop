import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createClient } from "@/lib/supabase/client";
import { fetchCampusBoundary } from "./campus-api";

vi.mock("@/lib/supabase/client", () => ({
  createClient: vi.fn(),
}));

const SQUARE = [
  [139.4, 35.56],
  [139.4, 35.57],
  [139.41, 35.57],
  [139.41, 35.56],
  [139.4, 35.56],
];

// supabase-js の from(...).select(...).eq(...).abortSignal(...).maybeSingle() をまねる。
function mockQuery(result: unknown) {
  const query = {
    select: vi.fn(() => query),
    eq: vi.fn(() => query),
    abortSignal: vi.fn(() => query),
    maybeSingle: vi.fn(() =>
      result instanceof Error
        ? Promise.reject(result)
        : Promise.resolve(result),
    ),
  };
  const from = vi.fn(() => query);
  vi.mocked(createClient).mockReturnValue({ from } as never);
  return { from, query };
}

describe("fetchCampusBoundary", () => {
  const signal = new AbortController().signal;

  beforeEach(() => {
    vi.clearAllMocks();
  });

  afterEach(() => {
    vi.clearAllMocks();
  });

  it("boundary を geometry に変えて読み、GeoJSON の MultiPolygon を返す", async () => {
    const { from, query } = mockQuery({
      data: {
        boundary: {
          crs: { type: "name", properties: { name: "EPSG:4326" } },
          type: "MultiPolygon",
          coordinates: [[SQUARE]],
        },
      },
      error: null,
    });

    await expect(fetchCampusBoundary(signal)).resolves.toEqual({
      type: "MultiPolygon",
      coordinates: [[SQUARE]],
    });
    expect(from).toHaveBeenCalledWith("campus");
    expect(query.select).toHaveBeenCalledWith("boundary:boundary::geometry");
    expect(query.eq).toHaveBeenCalledWith("id", 1);
    expect(query.abortSignal).toHaveBeenCalledWith(signal);
  });

  it.each([
    ["エラーが返った", { data: null, error: { message: "x" } }],
    ["行がない", { data: null, error: null }],
    [
      "GeoJSON でない（geography のまま）",
      { data: { boundary: "0106000020E6100000" }, error: null },
    ],
    ["通信で例外が出た", new Error("network")],
  ])("%s ときは null を返し、投げない", async (_, result) => {
    mockQuery(result);
    await expect(fetchCampusBoundary(signal)).resolves.toBeNull();
  });
});
