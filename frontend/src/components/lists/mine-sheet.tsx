"use client";

import { AnimatePresence, motion } from "motion/react";
import {
  type ReactNode,
  useEffect,
  useEffectEvent,
  useId,
  useState,
  useSyncExternalStore,
} from "react";
import { O2Button } from "@/components/drop/o2-button";
import { useMapContext } from "@/components/map/map-context";
import { Button } from "@/components/ui/button";
import { joinClassNames } from "@/components/ui/class-names";
import {
  CameraIcon,
  MicIcon,
  OfflineIcon,
  TrashIcon,
} from "@/components/ui/icons";
import { Modal } from "@/components/ui/modal";
import { Notice, NoticeAction } from "@/components/ui/notice";
import { useGeolocation } from "@/hooks/use-geolocation";
import { useNow } from "@/hooks/use-now";
import { useOnline } from "@/hooks/use-online";
import { getErrorMessage } from "@/lib/api/error-messages";
import {
  IN_RANGE_RELOAD_M,
  LIST_NOTICE_MS,
  LIST_SKELETON_DELAY_MS,
  LIST_TICK_MS,
  ROW_COLLAPSE_S,
  ROW_EXPIRE_S,
} from "@/lib/drop/list-config";
import {
  deleteMyDrop,
  type DropListItem,
  fetchMyDrops,
  isExpiringSoon,
  listRemainingLabel,
  loadedAgoLabel,
  previewLabel,
  visibleItems,
} from "@/lib/drop/mine";
import { createMyDropsStore, type RowStatus } from "@/lib/drop/mine-store";
import {
  applyOrder,
  itemDistanceM,
  type ListSort,
  listDistanceLabel,
  nearOrder,
} from "@/lib/drop/list-sort";
import type { GeoPosition } from "@/lib/geolocation/state";
import {
  type ActionBlock,
  actionBlock,
  actionBlockMessage,
} from "@/lib/location/action-block";
import { MAX_ACCURACY_M } from "@/lib/location/config";
import { displayedPosition } from "@/lib/map/location";
import { markerStage } from "@/lib/map/markers";
import type { SheetName } from "@/lib/overlay/query";
import { ListEmpty, ListSkeleton, RowAlert, StageIcon } from "./list-parts";
import { ListSheet } from "./list-sheet";
import { SortMenu } from "./sort-menu";

// 401・403・見られなくなったときの呼び出し先。部品が付くたびに、最新のものに差し替える。
const handlers = {
  onLoginRequired: () => {},
  onOnboardingRequired: () => {},
  onGone: (message: string) => {
    void message;
  },
};

// ページ全体で 1 つだけ持つ（lib/drop/mine-store.ts）。部品が外れたら（ログインや A4 に移ったら）消す。
const store = createMyDropsStore({
  fetchList: fetchMyDrops,
  deleteDrop: deleteMyDrop,
  now: () => Date.now(),
  onLoginRequired: () => handlers.onLoginRequired(),
  onOnboardingRequired: () => handlers.onOnboardingRequired(),
  onGone: (message) => handlers.onGone(message),
});

type Props = {
  // ?sheet=mine を開いているか。
  open: boolean;
  // 削除の確かめ（?confirm=delete）を開いているか。
  confirmOpen: boolean;
  onClose: () => void;
  onSelectTab: (sheet: SheetName) => void;
  // 行を押した。B4（?drop=<id>）を開く。
  onOpenDrop: (id: string) => void;
  // 空のときの「Dropを置く」。C1 を開く。
  onPost: () => void;
  onOpenConfirm: () => void;
  onCloseConfirm: () => void;
  onLoginRequired: () => void;
  onOnboardingRequired: () => void;
};

// 自分の Drop（D1、docs/pages/lists.md、デザインキャンバス「D1 自分のDrop」と「D1・D2 の正常系以外」）。
// 開いたとき・つながったとき・表に戻ったとき・10m 動いたとき（仮。IN_RANGE_RELOAD_M）に GET /v1/me/drops を読む。
// 位置を渡して、25m 以内か（in_range）を判定してもらう。25m 以内の行だけに、削除の左に O2 ボタンを出す。
// 非表示の Drop は API が返さないので、出さない（#225）。表示名は出さない（すべて自分のため）。
// 一覧はこの部品が外れるまで（ログインや A4 に移るまで）メモリに残し、開き直したとき・オフラインのときに出す。
export function MineSheet({
  open,
  confirmOpen,
  onClose,
  onSelectTab,
  onOpenDrop,
  onPost,
  onOpenConfirm,
  onCloseConfirm,
  onLoginRequired,
  onOnboardingRequired,
}: Props) {
  const [notice, setNotice] = useState<string | null>(null);
  useEffect(() => {
    handlers.onLoginRequired = onLoginRequired;
    handlers.onOnboardingRequired = onOnboardingRequired;
    handlers.onGone = setNotice;
  }, [onLoginRequired, onOnboardingRequired]);

  // 外れたら（ログインや A4 に移ったとき）、一覧を消す。
  // 消さないと、ログインに戻ったときに前の人の一覧（中身の見出し）がメモリに残るため。
  useEffect(() => () => store.reset(), []);

  const state = useSyncExternalStore(
    store.subscribe,
    store.getSnapshot,
    store.getSnapshot,
  );

  const geo = useGeolocation(open);
  const online = useOnline();
  const { campus } = useMapContext();
  const now = useNow(LIST_TICK_MS);
  const position = displayedPosition(geo);
  const block = actionBlock({
    geo,
    campus,
    online,
    maxAccuracyM: MAX_ACCURACY_M,
  });

  // 読み込みは、その時点の位置で行う（位置が変わるたびに effect を動かさないため）。
  const loadNow = useEffectEvent(() => store.load(position));

  // 開いたとき・つながったときに読む。オフラインのうちは読まない（前に読めた一覧を出す）。閉じたら中断する。
  useEffect(() => {
    if (!open) return;
    if (online) loadNow();
    return () => store.stop();
  }, [open, online]);

  // 画面が表に戻ったら読み直す（寿命・in_range が変わっているかもしれないため）。
  useEffect(() => {
    if (!open) return;
    function onVisibilityChange() {
      if (document.visibilityState === "visible" && navigator.onLine) {
        loadNow();
      }
    }
    document.addEventListener("visibilitychange", onVisibilityChange);
    return () =>
      document.removeEventListener("visibilitychange", onVisibilityChange);
  }, [open]);

  // 歩いて近づいたときに O2 のボタンを出すため、動いたら読み直す。
  useEffect(() => {
    if (open && online) store.reloadIfMoved(position, IN_RANGE_RELOAD_M);
  }, [open, online, position]);

  // 知らせは、しばらくしたら消す。
  useEffect(() => {
    if (!notice) return;
    const timer = window.setTimeout(() => setNotice(null), LIST_NOTICE_MS);
    return () => window.clearTimeout(timer);
  }, [notice]);

  // 削除を確かめている行。リロードではモーダルを開き直さないので（use-overlay.ts）、メモリにだけ持つ。
  const [target, setTarget] = useState<DropListItem | null>(null);

  // 並び順。開くたびに寿命が短い順から始める（選んだ順を覚えておくかは未決）。
  // 近い順は選んだときの並び（ID の列）を持ち、開いている間は並べ直さない（押す前に行が動かないように）。
  // 距離だけを、位置に合わせて更新する。選び直したら並べ直す。
  const [sort, setSort] = useState<{ kind: ListSort; order: string[] }>({
    kind: "expiry",
    order: [],
  });
  const [wasOpen, setWasOpen] = useState(open);
  if (wasOpen !== open) {
    setWasOpen(open);
    if (open) setSort({ kind: "expiry", order: [] });
  }
  // 現在地が分からなくなったら、寿命が短い順に戻す。
  if (sort.kind === "near" && position === null) {
    setSort({ kind: "expiry", order: [] });
  }

  const visible = state.items ? visibleItems(state.items, now) : null;
  const items =
    visible && sort.kind === "near" ? applyOrder(visible, sort.order) : visible;

  function selectSort(kind: ListSort) {
    if (kind === "near" && position && visible) {
      setSort({ kind, order: nearOrder(visible, position) });
    } else {
      setSort({ kind: "expiry", order: [] });
    }
  }

  // 行に出す距離（どちらの並び順でも出す）。25m 以内（in_range が true）なら、距離でなく「25m以内」。
  // ぼかした位置から測った距離と、正確な位置での判定が食い違って見えないようにするため。
  function distanceOf(item: DropListItem): string | null {
    if (!position) return null;
    if (item.in_range === true) return "25m以内";
    return listDistanceLabel(itemDistanceM(item, position));
  }

  return (
    <>
      <ListSheet
        open={open}
        current="mine"
        onSelect={onSelectTab}
        onClose={onClose}
      >
        <ListBand
          online={online}
          failed={state.failed}
          hasItems={items !== null}
          loadedAt={state.loadedAt}
          block={items && items.length > 0 ? block : null}
          now={now}
          onReload={() => store.load(position)}
        />
        {items === null ? (
          state.loading && (
            <>
              <div className="flex items-center justify-between gap-2">
                <p role="status" className="m-0 text-[13px] text-ink-sub">
                  読み込んでいます…
                </p>
                {/* 並び順は、読み込みが終わるまで押せない。 */}
                <SortMenu
                  sort={sort.kind}
                  onSelect={selectSort}
                  nearDisabled={position === null}
                  disabled
                />
              </div>
              {/* 早く読めたときに箱がちらつかないよう、少し待ってから出す（仮。LIST_SKELETON_DELAY_MS）。 */}
              <motion.div
                initial={{ opacity: 0 }}
                animate={{ opacity: 1 }}
                transition={{
                  delay: LIST_SKELETON_DELAY_MS / 1000,
                  duration: 0,
                }}
              >
                <ListSkeleton />
              </motion.div>
            </>
          )
        ) : items.length === 0 ? (
          <ListEmpty
            title="置いているDropはありません"
            action={<Button onClick={onPost}>Dropを置く</Button>}
          >
            置いたDropは、寿命が尽きるとここから消えます
          </ListEmpty>
        ) : (
          <>
            <div className="flex items-center justify-between gap-2">
              <p className="m-0 text-[13px] font-medium text-ink-sub">
                {items.length}件
              </p>
              <SortMenu
                sort={sort.kind}
                onSelect={selectSort}
                nearDisabled={position === null}
              />
            </div>
            <ul className="-mx-4 m-0 list-none border-t border-divider p-0">
              <AnimatePresence initial={false}>
                {items.map((item) => (
                  <MineRow
                    key={item.id}
                    item={item}
                    now={now}
                    status={state.rows.get(item.id) ?? null}
                    distance={distanceOf(item)}
                    distanceFirst={sort.kind === "near"}
                    // オフラインのときは送れないので、O2 ボタンを出さない。
                    near={online && item.in_range === true}
                    position={position}
                    block={block}
                    onOpen={() => onOpenDrop(item.id)}
                    onDelete={() => {
                      setTarget(item);
                      onOpenConfirm();
                    }}
                    onSent={(expiresAt) => store.extend(item.id, expiresAt)}
                    onGone={() =>
                      store.drop(item.id, getErrorMessage("not_found"))
                    }
                    onLoginRequired={onLoginRequired}
                    onOnboardingRequired={onOnboardingRequired}
                  />
                ))}
              </AnimatePresence>
            </ul>
          </>
        )}
      </ListSheet>
      <DeleteConfirm
        open={open && confirmOpen && target !== null}
        target={target}
        onCancel={onCloseConfirm}
        onDelete={() => {
          onCloseConfirm();
          if (target) void store.remove(target.id);
        }}
      />
      {notice && (
        <p
          role="status"
          className="fixed inset-x-4 bottom-[max(24px,env(safe-area-inset-bottom))] z-20 mx-auto m-0 w-fit max-w-sm rounded-xl border border-line bg-white px-4 py-3 text-sm font-bold text-ink shadow-float"
        >
          {notice}
        </p>
      )}
    </>
  );
}

type BandProps = {
  online: boolean;
  failed: boolean;
  // 一度でも読めているか。
  hasItems: boolean;
  loadedAt: number | null;
  // 位置の問題。行がないときは null（帯を出さない）。
  block: ActionBlock | null;
  now: number;
  onReload: () => void;
};

// 一覧の上の帯（デザインキャンバス「D1・D2 の正常系以外」）。一覧そのものの問題を 1 つだけ出す。
// 優先する順は、オフライン → 読み込めない → 現在地が分からない。
function ListBand({
  online,
  failed,
  hasItems,
  loadedAt,
  block,
  now,
  onReload,
}: BandProps) {
  if (!online) {
    return (
      <Notice kind="warning" title="オフラインです" icon={OfflineIcon}>
        {hasItems && loadedAt !== null
          ? `${loadedAgoLabel(loadedAt, now)}。つながると、自動で読み込み直します`
          : "つながると、自動で読み込みます"}
      </Notice>
    );
  }
  if (failed) {
    // 一度も読めていなければ、帯の下に大きなボタンを出す。読めていれば、一覧を残して帯の中に置く。
    return hasItems ? (
      <Notice
        kind="error"
        title="一覧を読み込めませんでした"
        action={
          <NoticeAction onClick={onReload}>もう一度読み込む</NoticeAction>
        }
      >
        少し待ってから試してください
      </Notice>
    ) : (
      <>
        <Notice kind="error" title="一覧を読み込めませんでした">
          少し待ってから試してください
        </Notice>
        <Button className="self-center" onClick={onReload}>
          もう一度読み込む
        </Button>
      </>
    );
  }
  // 位置を渡せないと in_range が null になり、25m 以内かを出せない。探している途中は帯を出さない（すぐ分かることが多いため）。
  if (
    block &&
    (block.kind === "denied" ||
      block.kind === "unsupported" ||
      (block.kind === "no_position" && !block.searching))
  ) {
    return (
      <Notice
        kind="warning"
        title="現在地が分からないため、近くにあるかを表示できません"
      >
        {`中身は読めます。${actionBlockMessage(block, "o2").hint}`}
      </Notice>
    );
  }
  return null;
}

type RowProps = {
  item: DropListItem;
  now: number;
  status: RowStatus | null;
  // 距離（「約 60m」「25m以内」）。現在地が分からなければ null。
  distance: string | null;
  // 距離を残り寿命より先に出すか（近い順のとき）。
  distanceFirst: boolean;
  // O2 ボタンを出すか。
  near: boolean;
  position: GeoPosition | null;
  block: ActionBlock | null;
  onOpen: () => void;
  onDelete: () => void;
  onSent: (expiresAt: string) => void;
  onGone: () => void;
  onLoginRequired: () => void;
  onOnboardingRequired: () => void;
};

// 1 行。押すと B4。右に削除。25m 以内なら O2 ボタン。消えるときはたたむ（削除 0.2 秒、寿命が尽きたら薄くしてから 0.4 秒）。
function MineRow({
  item,
  now,
  status,
  distance,
  distanceFirst,
  near,
  position,
  block,
  onOpen,
  onDelete,
  onSent,
  onGone,
  onLoginRequired,
  onOnboardingRequired,
}: RowProps) {
  const titleId = useId();
  const expiresAt = Date.parse(item.expires_at);
  const stage = markerStage(expiresAt, now) ?? 0;
  const remaining = listRemainingLabel(expiresAt, now) ?? "まもなく溶けます";
  const label = previewLabel(item.preview);
  const deleting = status?.kind === "deleting";

  // 行の本体。O2 ボタンを出すときは、ボタンを削除の左に、理由を行の下に置く（O2Button の compact）。
  const row = (o2: ReactNode, o2Reason: ReactNode) => (
    <div
      className={joinClassNames(
        "flex flex-col gap-1 px-4 py-3",
        deleting && "opacity-40",
      )}
      aria-busy={deleting || undefined}
    >
      <div className="flex items-center gap-2">
        <button
          type="button"
          onClick={onOpen}
          disabled={deleting}
          className="grid min-w-0 flex-1 cursor-pointer grid-cols-[32px_minmax(0,1fr)] items-start gap-3 bg-transparent p-0 text-left focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary disabled:cursor-default"
        >
          <StageIcon stage={stage} />
          <span className="flex min-w-0 flex-col gap-1">
            <span
              id={titleId}
              className={joinClassNames(
                "truncate text-[15px] leading-normal",
                label.placeholder ? "text-ink-sub" : "text-ink",
              )}
            >
              {label.text}
            </span>
            <span className="flex flex-wrap items-center gap-1.5 text-xs text-ink-sub">
              {/* 寿命が短い順は「残り・距離」、近い順は「距離・残り」と、並べている方を先に出す。 */}
              {distanceFirst && distanceText}
              {distanceFirst && distanceText && <Dot />}
              <span
                className={
                  isExpiringSoon(expiresAt, now)
                    ? "font-bold text-warning"
                    : undefined
                }
              >
                {remaining}
              </span>
              {!distanceFirst && distanceText && <Dot />}
              {!distanceFirst && distanceText}
              {/* 本文があるときだけ、写真・音声の有無を印で添える（本文がなければ見出しで分かる）。 */}
              {!label.placeholder && item.preview.has_image && (
                <>
                  <CameraIcon size={14} />
                  <span className="sr-only">写真あり</span>
                </>
              )}
              {!label.placeholder && item.preview.has_audio && (
                <>
                  <MicIcon size={14} />
                  <span className="sr-only">音声あり</span>
                </>
              )}
            </span>
          </span>
        </button>
        {o2}
        <button
          type="button"
          aria-label="削除する"
          aria-describedby={titleId}
          onClick={onDelete}
          disabled={deleting}
          className="inline-flex size-11 shrink-0 cursor-pointer items-center justify-center bg-transparent text-ink-sub focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary disabled:cursor-default"
        >
          <TrashIcon />
        </button>
      </div>
      {o2Reason && <div className="pl-11">{o2Reason}</div>}
      {status?.kind === "failed" && (
        <div className="pl-11">
          <RowAlert>{status.message}</RowAlert>
        </div>
      )}
    </div>
  );

  // 距離は、近い順のときは強めて出す（並べている基準のため）。
  const distanceText = distance ? (
    distanceFirst ? (
      <strong className="font-bold text-ink">{distance}</strong>
    ) : (
      <span>{distance}</span>
    )
  ) : null;

  return (
    <motion.li
      exit={{ opacity: 0, height: 0 }}
      transition={{ duration: deleting ? ROW_COLLAPSE_S : ROW_EXPIRE_S }}
      className="overflow-hidden border-b border-divider"
    >
      {near && !deleting ? (
        <O2Button
          compact={({ button, reason }) => row(button, reason)}
          dropId={item.id}
          position={position}
          block={block}
          near
          onSent={onSent}
          onGone={onGone}
          onLoginRequired={onLoginRequired}
          onOnboardingRequired={onOnboardingRequired}
        />
      ) : (
        row(null, null)
      )}
    </motion.li>
  );
}

// 残り寿命と距離の区切り。読み上げない。
function Dot() {
  return <span aria-hidden="true">・</span>;
}

type ConfirmProps = {
  open: boolean;
  target: DropListItem | null;
  onCancel: () => void;
  onDelete: () => void;
};

// 削除の確かめ（?confirm=delete、デザインキャンバス「D1 削除の確かめ」）。取り消せないので「やめる」にフォーカスを置く。
// 「拾った人の一覧からも消えます」は、lists.md の未決事項が決まるまで書かない。
function DeleteConfirm({ open, target, onCancel, onDelete }: ConfirmProps) {
  return (
    <Modal
      open={open}
      onClose={onCancel}
      title="このDropを削除しますか？"
      description={
        <>
          {target && (
            <span className="mb-2 block truncate rounded-[10px] bg-placeholder px-3 py-2.5 text-[13px] leading-[1.6] text-ink">
              {previewLabel(target.preview).text}
            </span>
          )}
          削除すると元に戻せません。
        </>
      }
    >
      <Button variant="danger" className="w-full" onClick={onDelete}>
        削除する
      </Button>
      <Button
        variant="secondary"
        className="w-full"
        autoFocus
        onClick={onCancel}
      >
        やめる
      </Button>
    </Modal>
  );
}
