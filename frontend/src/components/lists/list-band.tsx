import { Button } from "@/components/ui/button";
import { OfflineIcon } from "@/components/ui/icons";
import { Notice, NoticeAction } from "@/components/ui/notice";
import type { ListBand as Band } from "@/lib/drop/list-band";

type Props = {
  // 何を出すか（lib/drop/list-band.ts の listBand）。null なら何も出さない。
  band: Band | null;
  onReload: () => void;
};

// 一覧（D1・D2）の上の帯（デザインキャンバス「D1・D2 の正常系以外」）。色は FE-18 と同じ（警告は黄色、エラーは赤）。
export function ListBand({ band, onReload }: Props) {
  if (!band) return null;
  switch (band.kind) {
    case "offline":
      return (
        <Notice kind="warning" title="オフラインです" icon={OfflineIcon}>
          {band.body}
        </Notice>
      );
    case "failed":
      // 一度でも読めていれば、一覧を残して帯の中で読み直す。読めていなければ、帯の下に大きなボタンを出す。
      return band.loaded ? (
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
    case "no_position":
      return (
        <Notice
          kind="warning"
          title="現在地が分からないため、近くにあるかを表示できません"
        >
          {band.body}
        </Notice>
      );
  }
}
