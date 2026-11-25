import { describe, expect, it, vi } from "vitest";
import { WATCH_OPTIONS } from "./state";
import { createGeolocationStore, type GeolocationLike } from "./store";

// 座標はダミー値だけを使う。
const pos = {
  coords: { latitude: 0, longitude: 0, accuracy: 10, heading: null },
  timestamp: 1000,
} as GeolocationPosition;
const position = {
  lat: 0,
  lng: 0,
  accuracyM: 10,
  timestamp: 1000,
  heading: null,
};

function fakeGeolocation() {
  let success: PositionCallback | undefined;
  let failure: PositionErrorCallback | null | undefined;
  const watchPosition = vi.fn<GeolocationLike["watchPosition"]>(
    (onSuccess, onError) => {
      success = onSuccess;
      failure = onError;
      return 7;
    },
  );
  const clearWatch = vi.fn<GeolocationLike["clearWatch"]>();
  return {
    geolocation: { watchPosition, clearWatch },
    emit: () => success?.(pos),
    fail: (code: number) =>
      failure?.({ code } as unknown as GeolocationPositionError),
  };
}

describe("createGeolocationStore", () => {
  it("使い始めるまで監視しない", () => {
    const fake = fakeGeolocation();
    const store = createGeolocationStore(fake.geolocation);
    expect(fake.geolocation.watchPosition).not.toHaveBeenCalled();
    expect(store.getSnapshot()).toEqual({ status: "locating" });
  });

  it("timeout を含むオプションで監視する", () => {
    const fake = fakeGeolocation();
    createGeolocationStore(fake.geolocation).acquire();
    expect(fake.geolocation.watchPosition).toHaveBeenCalledWith(
      expect.any(Function),
      expect.any(Function),
      WATCH_OPTIONS,
    );
    expect(WATCH_OPTIONS.timeout).toEqual(expect.any(Number));
  });

  it("複数の画面が使っても監視は 1 本だけ", () => {
    const fake = fakeGeolocation();
    const store = createGeolocationStore(fake.geolocation);
    store.acquire();
    store.acquire();
    expect(fake.geolocation.watchPosition).toHaveBeenCalledTimes(1);
  });

  it("位置を受け取ったら、購読している全員に知らせる", () => {
    const fake = fakeGeolocation();
    const store = createGeolocationStore(fake.geolocation);
    const a = vi.fn();
    const b = vi.fn();
    store.subscribe(a);
    store.subscribe(b);
    store.acquire();

    fake.emit();

    expect(store.getSnapshot()).toEqual({ status: "ready", position });
    expect(a).toHaveBeenCalledTimes(1);
    expect(b).toHaveBeenCalledTimes(1);
  });

  it("エラーでは直前の位置を残す", () => {
    const fake = fakeGeolocation();
    const store = createGeolocationStore(fake.geolocation);
    store.acquire();
    fake.emit();

    fake.fail(3);

    expect(store.getSnapshot()).toEqual({
      status: "error",
      reason: "timeout",
      lastPosition: position,
    });
  });

  it("全員が使い終わるまで監視を止めない", () => {
    const fake = fakeGeolocation();
    const store = createGeolocationStore(fake.geolocation);
    const releaseA = store.acquire();
    const releaseB = store.acquire();

    releaseA();
    expect(fake.geolocation.clearWatch).not.toHaveBeenCalled();

    releaseB();
    expect(fake.geolocation.clearWatch).toHaveBeenCalledWith(7);
  });

  it("止めたら状態を locating に戻し、購読者に知らせる", () => {
    const fake = fakeGeolocation();
    const store = createGeolocationStore(fake.geolocation);
    const listener = vi.fn();
    store.subscribe(listener);
    const release = store.acquire();
    fake.emit();
    listener.mockClear();

    release();

    expect(store.getSnapshot()).toEqual({ status: "locating" });
    expect(listener).toHaveBeenCalledTimes(1);
  });

  it("同じ使い終わりを 2 回伝えても、ほかの画面の監視を止めない", () => {
    const fake = fakeGeolocation();
    const store = createGeolocationStore(fake.geolocation);
    const releaseA = store.acquire();
    store.acquire();

    releaseA();
    releaseA();

    expect(fake.geolocation.clearWatch).not.toHaveBeenCalled();
  });

  it("止めたあと使い始めると、監視をやり直す", () => {
    const fake = fakeGeolocation();
    const store = createGeolocationStore(fake.geolocation);
    store.acquire()();
    store.acquire();
    expect(fake.geolocation.watchPosition).toHaveBeenCalledTimes(2);
  });

  it("購読をやめたら知らせない", () => {
    const fake = fakeGeolocation();
    const store = createGeolocationStore(fake.geolocation);
    const listener = vi.fn();
    const unsubscribe = store.subscribe(listener);
    store.acquire();
    unsubscribe();

    fake.emit();

    expect(listener).not.toHaveBeenCalled();
  });
});
