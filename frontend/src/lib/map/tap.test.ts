import { describe, expect, it } from "vitest";
import { nearestMarkerId } from "./tap";

describe("nearestMarkerId", () => {
  it("候補がなければ null", () => {
    expect(nearestMarkerId({ x: 0, y: 0 }, [])).toBeNull();
  });

  it("タップした点にいちばん近い粒を選ぶ", () => {
    expect(
      nearestMarkerId({ x: 10, y: 10 }, [
        { id: "a", x: 30, y: 10 },
        { id: "b", x: 12, y: 14 },
        { id: "c", x: 0, y: 0 },
      ]),
    ).toBe("b");
  });

  it("同じ距離なら、先に見つかった粒を選ぶ", () => {
    expect(
      nearestMarkerId({ x: 0, y: 0 }, [
        { id: "a", x: 5, y: 0 },
        { id: "b", x: 0, y: 5 },
      ]),
    ).toBe("a");
  });
});
