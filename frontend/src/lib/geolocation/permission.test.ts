import { afterEach, describe, expect, it, vi } from "vitest";
import { readLocationPermission } from "./permission";

describe("readLocationPermission", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("許可の状態をそのまま返す", async () => {
    vi.stubGlobal("navigator", {
      permissions: { query: async () => ({ state: "granted" }) },
    });
    await expect(readLocationPermission()).resolves.toBe("granted");
  });

  it("Permissions API がなければ unknown を返す", async () => {
    vi.stubGlobal("navigator", {});
    await expect(readLocationPermission()).resolves.toBe("unknown");
  });

  it("問い合わせが失敗したら unknown を返す", async () => {
    vi.stubGlobal("navigator", {
      permissions: {
        query: async () => {
          throw new TypeError("unsupported");
        },
      },
    });
    await expect(readLocationPermission()).resolves.toBe("unknown");
  });
});
