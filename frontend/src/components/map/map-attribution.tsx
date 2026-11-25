// 地図の出典表記（FE-06、docs/design/visual-design.md）。
// 右下は投稿ボタン、左下は O2 タンクが使うので、MapLibre の表記（四隅にしか置けない）は使わず、
// 下端の中央に置く。両脇の部品（端から 16px ＋ 幅 64px）と重ならないよう左右に 96px 空け、
// 収まらなければ折り返す。
// OpenFreeMap が求める表記（OpenFreeMap、© OpenMapTiles、OpenStreetMap のデータ）と、
// キャンパスの境界の出典（© OpenStreetMap contributors。ODbL）を、OpenStreetMap を 1 つにまとめて出す。
const LINKS = [
  { href: "https://openfreemap.org", label: "OpenFreeMap" },
  { href: "https://www.openmaptiles.org/", label: "© OpenMapTiles" },
  {
    href: "https://www.openstreetmap.org/copyright",
    label: "© OpenStreetMap contributors",
  },
];

export function MapAttribution() {
  return (
    <div className="pointer-events-none absolute inset-x-24 bottom-[max(4px,env(safe-area-inset-bottom))] flex justify-center">
      <p className="pointer-events-auto rounded bg-white/80 px-1.5 py-0.5 text-center text-[10px] leading-snug text-ink-sub">
        {LINKS.map((link, i) => (
          <span key={link.href}>
            {i > 0 && " "}
            <a
              href={link.href}
              target="_blank"
              rel="noopener noreferrer"
              className="underline-offset-2 hover:underline"
            >
              {link.label}
            </a>
          </span>
        ))}
      </p>
    </div>
  );
}
