"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { PostPreview, type PlaceStatus } from "@/components/post/post-preview";
import { PostSheet } from "@/components/post/post-sheet";
import { DropSheet } from "@/components/drop/drop-sheet";
import { ListsSheet } from "@/components/lists/lists-sheet";
import { SettingsSheet } from "@/components/settings/settings-sheet";
import { DropTap } from "./drop-tap";
import { MapMenu } from "./map-menu";
import { O2TankGauge } from "./o2-tank";
import { useMapContext } from "./map-context";
import { MapStatusView } from "./map-status-view";
import { Button } from "@/components/ui/button";
import { Fab } from "@/components/ui/fab";
import { Modal } from "@/components/ui/modal";
import { useGeolocation } from "@/hooks/use-geolocation";
import { useNickname } from "@/hooks/use-nickname";
import { useO2Tank } from "@/hooks/use-o2-tank";
import { useOverlay } from "@/hooks/use-overlay";
import { usePostDraft } from "@/hooks/use-post-draft";
import type { GeoPosition } from "@/lib/geolocation/state";
import { displayedPosition } from "@/lib/map/location";
import { parseOverlay } from "@/lib/overlay/query";
import { PLACED_NOTICE_MS } from "@/lib/post/config";
import { type Draft, postDraft } from "@/lib/post/draft";
import { placeDraft, type PlaceResult, placeFailure } from "@/lib/post/place";
import { previewReadiness } from "@/lib/post/validate";

type Props = {
  // 401 unauthorized が返ったら呼ぶ（A2 のログインへ戻す）。
  onLoginRequired: () => void;
  // 403 nickname_required・guidelines_required が返ったら呼ぶ（A4 を出す）。
  // A4 が終わると地図に戻り、クエリ（?sheet=post-preview）が残っているので P2 が開き直る。
  onOnboardingRequired: () => void;
  // 設定（D3）でログアウトを押した（A2 のログインへ戻す）。
  onSignOut: () => void;
  // 設定（D3）でアカウントを削除できた（A1 のようこそへ戻す）。
  onAccountDeleted: () => void;
};

// 地図の上に重ねる部品。開閉はクエリと履歴で扱う（useOverlay）。
// useOverlay が useSearchParams を使うので、呼び出し側で <Suspense> に包む。
//
// C1 の流れ（docs/pages/post.md）：投稿ボタン → 入力（?sheet=post）→ プレビュー（?sheet=post-preview）
// → 長押し（またはキーボード・読み上げ機能では ?confirm=place の確かめ）→ POST /v1/drops
// → 落とす演出（C2）→ 地図に戻る。
// 送信の状態はここで持つ。送っている途中でシートが閉じられても、通信は最後まで待つ
// （中断しても、サーバーで置かれているかもしれないため）。そのときは演出を出さない。
// 送っている間は、Realtime で届いた新しい粒を地図に出さない（着地より先に粒が出ないように。lib/map/marker-hold.ts）。
export function MapOverlays({
  onLoginRequired,
  onOnboardingRequired,
  onSignOut,
  onAccountDeleted,
}: Props) {
  const overlay = useOverlay();
  const draft = usePostDraft();
  const inputOpen = overlay.sheet === "post";
  const previewOpen = overlay.sheet === "post-preview";
  const posting = inputOpen || previewOpen;
  // 一覧（D1・D2）。地図の上 56px だけを残すので、上部の導線・状態の帯・タンク・投稿ボタンを隠す。
  const listOpen = overlay.sheet === "mine" || overlay.sheet === "picked";
  // 設定（D3）も、一覧と同じく地図の上 56px だけを残す。
  const settingsOpen = overlay.sheet === "settings";
  const tallOpen = listOpen || settingsOpen;
  const nickname = useNickname(posting, onLoginRequired);
  const geo = useGeolocation(posting);
  const tank = useO2Tank(onLoginRequired);
  const { setMarkerHold } = useMapContext();

  const [status, setStatus] = useState<PlaceStatus>({ kind: "idle" });
  // 400 invalid_request の文言と、そのときの下書き。下書きが変わったら出さない（直した後も誤りに見えないように）。
  const [submitError, setSubmitError] = useState<{
    message: string;
    draft: Draft;
  } | null>(null);
  const [placedNotice, setPlacedNotice] = useState(false);
  const sendingRef = useRef(false);
  // 置けて、P2 で演出を流している間の結果。演出を終えたら（または P2 を離れたら）知らせに使う。
  const placedRef = useRef<PlaceResult | null>(null);

  // 下書きのないプレビュー（リロードや URL を直接開いたとき）は、入力の段階に戻す。
  useEffect(() => {
    if (
      previewOpen &&
      !sendingRef.current &&
      !placedRef.current &&
      !previewReadiness(draft).ready
    ) {
      overlay.returnToSheet("post");
    }
  }, [previewOpen, draft, overlay]);

  // 成功の知らせは、しばらくしたら消す。
  useEffect(() => {
    if (!placedNotice) return;
    const timer = window.setTimeout(
      () => setPlacedNotice(false),
      PLACED_NOTICE_MS,
    );
    return () => window.clearTimeout(timer);
  }, [placedNotice]);

  // 置いた後の処理（落とす演出を終えたあと、または P2 の外で置けたとき）。粒を戻し、知らせを出す。
  const onPlaced = useCallback(
    (result: PlaceResult) => {
      void result;
      setMarkerHold({ kind: "none" });
      setPlacedNotice(true);
    },
    [setMarkerHold],
  );

  // 落とす演出を終えた、または演出の途中で P2 を離れた。閉じてから下書きを消し、知らせを出す。
  const finishPlaced = useCallback(() => {
    const result = placedRef.current;
    if (!result) return;
    placedRef.current = null;
    setStatus({ kind: "idle" });
    const current = parseOverlay(window.location.search);
    if (current.sheet === "post" || current.sheet === "post-preview") {
      overlay.closeAll();
    }
    postDraft.clear();
    onPlaced(result);
  }, [overlay, onPlaced]);

  // 演出の途中で P2 を離れたら（戻るボタンなど）、演出は流さずに終える。
  useEffect(() => {
    if (!previewOpen && status.kind === "placed") finishPlaced();
  }, [previewOpen, status.kind, finishPlaced]);

  async function place(position: GeoPosition) {
    if (sendingRef.current) return;
    const sentDraft = postDraft.getSnapshot();
    if (!previewReadiness(sentDraft).ready) {
      overlay.returnToSheet("post");
      return;
    }
    sendingRef.current = true;
    setStatus({ kind: "sending" });
    setMarkerHold({ kind: "new" });
    const outcome = await placeDraft(sentDraft, position);
    sendingRef.current = false;
    // いま開いている画面は、送っている間に変わっていることがあるので、その時点のクエリで見る。
    const current = parseOverlay(window.location.search);
    const onPreview = current.sheet === "post-preview";

    if (outcome.ok) {
      // P2 にいれば、落とす演出を流してから閉じる（finishPlaced）。
      if (onPreview) {
        placedRef.current = outcome.result;
        setMarkerHold({ kind: "one", id: outcome.result.id });
        setStatus({ kind: "placed", id: outcome.result.id });
        return;
      }
      setStatus({ kind: "idle" });
      // 閉じてから下書きを消す（先に消すと、下書きのないプレビューとして入力に戻ってしまう）。
      if (current.sheet === "post" || onPreview) overlay.closeAll();
      postDraft.clear();
      onPlaced(outcome.result);
      return;
    }

    setMarkerHold({ kind: "none" });
    const failure = placeFailure(outcome.code);
    switch (failure.kind) {
      case "login":
        setStatus({ kind: "idle" });
        onLoginRequired();
        return;
      case "onboarding":
        setStatus({ kind: "idle" });
        onOnboardingRequired();
        return;
      case "input":
        setStatus({ kind: "idle" });
        setSubmitError({ message: failure.message, draft: sentDraft });
        if (onPreview) overlay.returnToSheet("post");
        return;
      case "retry":
        // プレビューを離れていたら、失敗の帯は出さない（入力は残っている）。
        setStatus(
          onPreview
            ? { kind: "failed", message: failure.message }
            : { kind: "idle" },
        );
        return;
    }
  }

  return (
    <>
      {/* 状態の帯・札（FE-18）。P2 と Drop のシートは、それぞれの画面で理由を出すので隠す。 */}
      {/* 一覧は、一覧の上の帯で理由を出すので隠す。設定は、地図の上 56px だけを残すので隠す。 */}
      {!previewOpen && !tallOpen && overlay.dropId === null && (
        <MapStatusView posting={inputOpen} />
      )}
      {/* 上部の導線（B1）。P2 は地図を全画面で見せるので、一覧と設定は導線の位置までシートが来るので隠す。 */}
      {!previewOpen && !tallOpen && (
        <MapMenu
          onOpenPicked={() => overlay.openSheet("picked")}
          onOpenMine={() => overlay.openSheet("mine")}
          onOpenSettings={() => overlay.openSheet("settings")}
        />
      )}
      <DropTap
        enabled={!posting}
        selectedId={overlay.dropId}
        onOpen={(id) => overlay.openDrop(id)}
      />
      {/* 一覧から開いた B4 が上に出るよう、Drop のシートより先に置く。 */}
      <ListsSheet
        sheet={overlay.sheet}
        covered={overlay.dropId !== null}
        confirmOpen={overlay.confirm === "delete"}
        onClose={() => overlay.close("sheet")}
        onSelectTab={(sheet) => overlay.returnToSheet(sheet)}
        onOpenDrop={(id) => overlay.openDrop(id)}
        onShowOnMap={(id) => overlay.closeSheetAndOpenDrop(id)}
        onPost={() => overlay.openSheet("post")}
        onOpenConfirm={() => overlay.openConfirm("delete")}
        onCloseConfirm={() => overlay.close("confirm")}
        onLoginRequired={onLoginRequired}
        onOnboardingRequired={onOnboardingRequired}
      />
      <SettingsSheet
        open={settingsOpen}
        confirm={overlay.confirm}
        onClose={() => overlay.close("sheet")}
        onOpenConfirm={(name) => overlay.openConfirm(name)}
        onCloseConfirm={() => overlay.close("confirm")}
        onLoginRequired={onLoginRequired}
        onOnboardingRequired={onOnboardingRequired}
        onSignOut={onSignOut}
        onAccountDeleted={onAccountDeleted}
      />
      <DropSheet
        id={overlay.dropId}
        onClose={() => overlay.close("drop")}
        reportOpen={overlay.confirm === "report"}
        onOpenReport={() => overlay.openConfirm("report")}
        onCloseReport={() => overlay.close("confirm")}
        onLoginRequired={onLoginRequired}
        onOnboardingRequired={onOnboardingRequired}
      />
      {/* O2 タンク（visual-design.md §4）。左下、端から 16px。投稿ボタンと同じく、投稿の入力画面とプレビューを開いている間は隠す。
          読み込めるまで（読めないときも）は出さない。 */}
      {!posting && !tallOpen && tank && (
        <O2TankGauge
          tank={tank}
          className="fixed bottom-[max(16px,env(safe-area-inset-bottom))] left-4"
        />
      )}
      {/* 投稿ボタン（visual-design.md 2.5）。右下、端から 16px。C1 を開いている間は隠す。 */}
      {!posting && !tallOpen && (
        <Fab
          aria-label="Dropを置く"
          onClick={() => overlay.openSheet("post")}
          className="fixed right-4 bottom-[max(16px,env(safe-area-inset-bottom))]"
        />
      )}
      <PostSheet
        open={inputOpen}
        onClose={() => overlay.close("sheet")}
        onPreview={() => {
          // 前に開いたときの失敗の帯は出さない（まっさらな状態から始める）。
          setStatus((s) => (s.kind === "failed" ? { kind: "idle" } : s));
          overlay.openSheet("post-preview");
        }}
        nickname={nickname}
        submitError={submitError?.draft === draft ? submitError.message : null}
      />
      <PostPreview
        open={previewOpen}
        draft={draft}
        nickname={nickname}
        status={status}
        onBack={() => overlay.returnToSheet("post")}
        onPlace={(position) => void place(position)}
        onConfirm={() => overlay.openConfirm("place")}
        onLanded={finishPlaced}
      />
      <PlaceConfirm
        open={previewOpen && overlay.confirm === "place"}
        onCancel={() => overlay.close("confirm")}
        onPlace={() => {
          overlay.close("confirm");
          // 押した瞬間の、地図に出ている位置を送る（長押しのときと同じ）。最終的な判定はサーバーが行う。
          const position = displayedPosition(geo);
          if (position) void place(position);
        }}
      />
      {placedNotice && (
        <p
          role="status"
          className="fixed inset-x-4 bottom-24 z-10 mx-auto m-0 w-fit max-w-sm rounded-xl border border-line bg-white px-4 py-3 text-sm font-bold text-ink shadow-float"
        >
          Dropを置きました（残り 24時間）
        </p>
      )}
    </>
  );
}

type PlaceConfirmProps = {
  open: boolean;
  onCancel: () => void;
  onPlace: () => void;
};

// 長押しの代わりの道（?confirm=place）。キーボードや読み上げ機能で押したときに出す（文言は案）。
// リロードや URL を直接開いたときは、ほかのモーダルと同じく開き直さない（use-overlay.ts）。
function PlaceConfirm({ open, onCancel, onPlace }: PlaceConfirmProps) {
  return (
    <Modal
      open={open}
      onClose={onCancel}
      title="このDropを現在地に置きますか？"
      description="地図には、少しずらした位置で出ます。置いたDropは24時間で空気に溶けます"
    >
      <Button className="w-full" onClick={onPlace}>
        置く
      </Button>
      <Button variant="secondary" className="w-full" onClick={onCancel}>
        やめる
      </Button>
    </Modal>
  );
}
