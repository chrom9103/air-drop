import { describe, expect, it } from "vitest";
import { firstOnboardingScreen } from "./flow";

describe("firstOnboardingScreen", () => {
  it("未ログインなら、位置情報の許可に関係なく A1 から始める", () => {
    expect(
      firstOnboardingScreen({ signedIn: false, locationPermission: "granted" }),
    ).toBe("slides");
    expect(
      firstOnboardingScreen({ signedIn: false, locationPermission: "unknown" }),
    ).toBe("slides");
  });

  it("ログイン済みで位置情報が許可されていなければ A3 から始める", () => {
    for (const locationPermission of ["prompt", "denied", "unknown"] as const) {
      expect(
        firstOnboardingScreen({ signedIn: true, locationPermission }),
      ).toBe("location");
    }
  });

  it("ログイン済みで位置情報が許可されていれば A4 へ進む", () => {
    expect(
      firstOnboardingScreen({ signedIn: true, locationPermission: "granted" }),
    ).toBe("guidelines");
  });
});
