# Frontend 要件定義・開発ガイド

## 1. 概要

Next.js（App Router / TypeScript / Tailwind v4）を採用した、利用者・運営向けのWebフロントエンドです（`frontend/`）。
スマホのブラウザで使うことを前提にし、地図を常に表示して、それ以外の画面は地図の上に重ねるシートやモーダルで出します。

> [!TIP]
>
> - 各画面の個別仕様: [docs/pages/README.md](./pages/README.md)
> - API 仕様: [docs/api/README.md](./api/README.md)
> - 全体のルールと技術スタックの選定理由: [docs/requirements.md](./requirements.md)

---

## 2. 主要機能

1. **認証（A2、`/auth/callback`）**:
   - Supabase Auth ＋ `@supabase/ssr` によるDiscordログイン。middlewareと `auth/callback` はAuthWebAppから流用する（FE-01）。
2. **APIクライアント**:
   - Humaが出力するOpenAPIからOrvalで型とFetch関数を生成する。`NEXT_PUBLIC_API_URL` をAPIベースURLに使い、未設定時は開発用として `http://localhost:8080` を使う。生成物は `src/lib/api/generated/` に置き、直接編集しない。
   - APIクライアントの共通認証処理（Bearer）と `code` から画面文言への対応はFE-02で実装し、生成関数を利用する。
   - Goを**ブラウザから直接**呼び、Supabaseのアクセストークンを `Authorization: Bearer` で付ける。
   - エラーの `code` から画面の文言への対応表を持つ（[api/README.md](./api/README.md#5-エラーコードと画面表示)）。
   - Bearer は `NEXT_PUBLIC_API_URL` と同じ origin の URL にだけ付ける。署名付き URL（Supabase Storage）への直接アップロードには付けない。
   - 通信は既定 15 秒でタイムアウトする（仮の値。`frontend/src/lib/api/client.ts` の `DEFAULT_TIMEOUT_MS`）。タイムアウトは、トークンの取得と通信の両方に効く。
   - 失敗の扱い（利用側はこの両方を書く）: HTTP のエラー応答は戻り値の `status` と `data.code` で判定する。投げられるのは、2xx の型どおりでない応答と通信失敗（`ApiClientError`、`network_error` または `internal_error`）と、呼び出し側の中断（呼び出し側が渡した reason をそのまま）の3種類。中断は画面の通信エラーにしない。
   - 401 の HTML などで `code` がない場合は、ステータスから `unauthorized`・`rate_limited`・`internal_error` を補う。
   - API が 401 `unauthorized` を返したら、この端末のセッションを消し（`signOutLocally`。`frontend/src/lib/supabase/auth.ts`）、ログイン画面（A2）へ戻す。消すのは Auth サーバーとの通信で期限がないので、終わるのを待たずにログイン画面を出す（`frontend/src/lib/onboarding/leave.ts`）。消さないと、再読み込みでログイン済みと判定され、ログインと A4 を行き来し続けるため（例：利用者の行が消えた）。
   - `/v1/me` の通信（`frontend/src/lib/me/api.ts`）は、生成関数の結果も例外も `{ ok, me }` か `{ ok: false, code }` にそろえ、投げない。A4 で同意の後にニックネームが失敗しても、同意が通ったことを失わないため（送り直すときに同意を送り直さない）。
   - `AbortSignal.any` を使うため、対象ブラウザは主要なモダンブラウザ（2024 年以降の版）とする（推定。PR で確認する）。
3. **位置情報**:
   - `watchPosition` で現在地・誤差・許可の状態を扱うフック（FE-03）。進行方向（`heading`）も返し、`null`・`NaN`・0〜360 の範囲外は `null` にそろえる（FE-06）。
4. **地図（B1）**:
   - MapLibre GL JS ＋ OpenFreeMap。`next/dynamic` の `ssr: false` で読み込む（`src/components/map/map-screen.tsx`）。
   - スタイルは `public/map/style.json`。`npm run generate:map-style`（`scripts/generate-map-style.mts`）が OpenFreeMap の Positron を取ってきて、`src/lib/map/style.ts` の上書き（地名の日本語化と、数の比較の前に値があるかを確かめる `filter` の補い）を当てて書き出す。後者は見た目を変えず、値のない地物で MapLibre が出す警告（例：道路番号の看板の `["<=", ["get", "ref_length"], 6]` で「number を期待したが null だった」）をなくすためのもの。書き出した JSON もコミットし、見た目を固定する。Positron の修正を取り込むときは、生成し直して差分を確かめる。
   - タイル・文字の形・アイコンは、スタイルに書かれた OpenFreeMap の URL から読む（固定しない）。
   - 回転と傾きはできないようにし、北を常に上にする。出典表記は下端の中央に自分で出す（[visual-design.md](./design/visual-design.md) 3.3）。
   - 地図の設定値（仮の中心など）は `src/lib/map/config.ts` に置く。
   - キャンパスの境界は supabase-js で `campus` を読む（`src/lib/map/campus-api.ts`）。`boundary` は `geography` 型で、そのまま読むと 16 進の EWKB の文字列で返るので、`select("boundary:boundary::geometry")` で `geometry` に変えて GeoJSON で受け取る（開発用 Supabase で、`geography` は EWKB、`geometry` は GeoJSON で返ることを確かめた）。
   - 境界を読めたら、境界全体が入るように表示し（余白 24px）、動かせる範囲を境界のまわり +1km に限り（仮の値）、キャンパスの外側に白い幕（`#FFFFFF`・70%）を重ねる。読めなければ、仮の中心のまま幕を出さない。
   - MapLibre v6 は自分のファイルの隣にある `maplibre-gl-worker.mjs` を Worker として読むが、Next.js でバンドルすると隣にないので、`setWorkerUrl` で `new URL(..., import.meta.url)` の URL（Next.js が `/_next/static/media/` に配信する）を渡す（`src/components/map/map-view.tsx`）。
   - キャンパス外を白で薄くする表示、現在地・誤差の円・25mの円。
   - 現在地（`src/components/map/current-location.tsx`）：地図を開いたら位置情報の監視を始める（許可は A3 で取ってある）。印は MapLibre の `Marker` で描くので、地図のレイヤー（光の粒など）より上に出る。誤差の円と 25m の円は、64 角形の多角形にしてレイヤーで描く（`src/lib/map/location.ts`）。
   - 位置を出すのは、`ready` のときと、`timeout`・`unavailable` で直前の位置があるとき（直前の位置を出し続ける）。`locating`・`denied`・直前の位置がないときは出さない。誤差が上限を超えていてもそのまま出す。`timeout`・`unavailable` で直前の位置を出しているときは、印と 2 つの円を灰色 `#5A6478` にする（FE-18）。
   - 最初に現在地と境界の両方が分かったときに一度だけ、キャンパスの中にいれば現在地に移る（ズーム 18。仮の値）。外にいれば、キャンパス全体を見せたままにする。「現在地へ」ボタンでも移れる。
   - `drop_markers` の取得とRealtime購読、4段階の見た目、最低44pxのタップ範囲、期限切れの先消し。
   - 光の粒の一覧は `useDropMarkers`（`src/hooks/use-drop-markers.ts`、書き換えは `src/lib/map/markers.ts`）で持つ。先に `drop_markers` の変更の購読を始め（`postgres_changes_options.wait` で、サーバー側で購読が確立してから `SUBSCRIBED` を受ける）、つながったら全件を読む。読み終えるまでに届いた変更は、全件の上に順に当てる。つなぎ直したとき（もう一度 `SUBSCRIBED`）と、画面が表に戻ったとき（`visibilitychange`）と、端末がネットワークにつながったとき（`online`）は全件を読み直す。最初の読み込みで読めないときは粒を出さず、読み直しで読めないときはそれまでの粒を残す。最後の読み込みに失敗したかは `useMapContext` の `markersFailed` で、`reloadMarkers` で読み直す。
   - 状態の表示（E、FE-18。`src/components/map/map-status-view.tsx`、何を出すかは `src/lib/location/map-status.ts`）：上部の導線の下（地図の上端から 72px。`MAP_STATUS_TOP_PX`。ノッチのある端末では、導線と同じだけ下げる）に、帯（警告・エラー）か白い札を 1 つだけ出す。優先する順は、拒否 → 使えないブラウザ → 現在地を取得できない → オフライン → 誤差が上限超え → キャンパスの外（以上、警告の帯）→ 光の粒を読み込めない（エラーの帯。オンラインのとき）→ 現在地を探している → 現在地を更新できない（以上、白い札）。帯は閉じられず、直ったら消す。出すのは地図と C1 の入力のときだけで、P2・Drop のシート（B2〜B4）・一覧（D1）では隠す。文言は `src/lib/location/action-block.ts` の `mapBandMessage`（C1 の入力のときは `placeInputMessage`）。
   - 粒は GeoJSON のソース 1 つと `circle` レイヤー 2 枚（最上段の光、粒）で描く（`src/components/map/markers-layer.ts`）。段階ごとの直径・不透明度は `match` の式で決め、重なり順は `circle-sort-key` で期限が早いほど上にする。粒は現在地の円より上、現在地の矢印（DOM）より下。描く内容（段階・位置・期限）が変わったときだけ、ソースを書き直す（`markersKey`）。
   - 粒のタップ（`src/components/map/drop-tap.tsx`、判定は `src/lib/map/tap.ts`）は、タップした点を中心に 44px の四角で `queryRenderedFeatures` を引き、画面上でいちばん近い粒の `?drop=<id>` を開く。C1（入力・プレビュー）を開いている間は受けない。`?drop=<id>` の粒には、`#1B2233`・2px の輪（直径は粒の直径＋12px）を付ける。一覧にない粒なら何も描かない。粒は地図のレイヤーなので、キーボードや読み上げ機能では選べない（D2 の一覧から開ける道で補う）。
   - `?drop=<id>` のシート（B2〜B4。`src/components/drop/drop-sheet.tsx`）の状態は、React の外のストア（`src/lib/drop/session.ts`）に持ち、`useSyncExternalStore` で読む。開いたときに何をするか（拾う・`GET` で確かめる・粒の一覧を待つ）は `planOpen`（`src/lib/drop/open.ts`）で決める。距離と方角は `src/lib/map/geo.ts`、残り寿命の表示は `src/lib/drop/remaining.ts`。粒の一覧は `useMapContext` の `markers`（最初の読み込みが終わるまでは `null`）で共有する。
   - `DELETE` で届くのは主キーだけ（既定の replica identity。推定）なので、`drop_id` だけで消す。
   - 30 秒ごと（仮の値。`MARKER_TICK_MS`）と画面が表に戻ったときに、端末の時計で残り寿命の段階（3 時間・24 時間・72 時間が境目で、下の値を含む）を計算し直し、期限を過ぎた粒を先に消す。手元で消した粒も一覧には残し、期限の前に O2 を受けていた（`UPDATE` が届いた）ら出し直す。サーバーから削除が届いたら一覧からも消す。
   - O2 タンク（`src/components/map/o2-tank.tsx`）は左下に置き、投稿ボタンと同じく、投稿の入力画面とプレビューを開いている間は隠す。地図を開いたときと画面が表に戻ったときに `GET /v1/me` を読み（`src/hooks/use-o2-tank.ts`）、読めるまで（読めないときも）は出さない。状態は React の外のストア（`src/lib/me/tank.ts` の `o2Tank`）に持ち、O2 を送った後は返ってきたタンクの状態を `o2Tank.set` で入れる（O2 ボタン、FE-10）。読み込みの途中で `set` されたら、古い `GET` の応答では上書きしない。401 でログインへ戻すときに消す。
   - 水位は `1 - (ready_at - 今) / 1時間` を 0〜1 に収めた値で、10 秒ごと（仮の値。`TANK_TICK_MS`）に計算し直す。`ready_at` はサーバーの時刻、今は端末の時計なので、端末の時計がずれていると見た目の満タンと実際に送れる時刻もずれる。補正はせず、最終的な判定はサーバーに任せる（満たなければ 409 `tank_not_full`）。
   - タンクはボタンにせず、画像（`role="img"`）として「満タン。O2を送れます」か「O2を貯めています」と読ませる。タップしても何も起こらない（どの仕様書にも動きの定めがないため）。
   - O2 ボタン（FE-10。`src/components/drop/o2-button.tsx`、判定と通信は `src/lib/drop/o2.ts`）は、Drop の中身・自分の Drop・拾った Drop の一覧で共通に使う。25m（＋誤差）以内かは呼ぶ側が渡す（中身のシートは光の粒の位置から計算し、一覧は API の `in_range` を使う想定）。押せない理由は、位置の問題（`actionBlock`）→ 遠い → タンクが満タンでない（あと○分。切り上げ、最小 1 分）の順に 1 つだけ、ボタンの下に出す。文言は `docs/pages/README.md` 3.1 の表を使い、表にない位置の問題は `actionBlockMessage(block, "o2")` の hint を使う。タンクを読めていないときは押せるようにして、判定はサーバーに任せる。
   - 送れたら、返ってきたタンクの状態を `o2Tank.set` で入れ、延びた寿命を呼ぶ側に返す（中身のシートは見出しの残り寿命を書き換える）。ボタンの下には「O2を送りました」を 3 秒（仮の値。`SENT_NOTICE_MS`）出してから、タンクの理由に戻す。O2 の数や延びた時間は出さない。失敗したら、`code` の文言をボタンの下にエラーの色で出す。409 `tank_not_full` のときは `GET /v1/me` でタンクを読み直す。404 は「このDropは空気に溶けました」、401・403 はログイン・A4 へ。別の Drop に替わったり閉じたりしたら、通信を中断して結果を捨てる。
   - 通報（FE-19。`src/components/drop/report-sheet.tsx`、入力の判定・通信・失敗の行き先は `src/lib/drop/report.ts`）：B4 の下の行を、左に O2 ボタン（幅は文字に合わせて最小 168px）、右に旗の丸いボタン（直径 48px・文字なし。読み上げは「このDropを通報する」）にする。自分の Drop（`is_mine`）には旗を出さない。`is_reported` が `true` なら塗りの旗にして押せなくする（読み上げは「通報済み」）。旗を押すと、B4 の上に通報のシート（`?confirm=report`）を重ねる。理由（6 種類。`REPORT_REASONS`）を 1 つ選ぶまでは「通報する」を押せず、ボタンの下に「理由を1つ選んでください」を出す。補足は任意で、コードポイントで数えて 500 字を超えたら欄を赤くし、押せなくする。空白だけの補足は送らない。閉じる・Esc・戻るで、何も送らずに閉じる。入力はシートの中の部品が持つので、閉じると消える。送っている途中は「送っています…」にして、選択肢と補足を触れなくする。閉じたら通信を中断して結果を捨てる。204 と 409 `already_reported` はシートを閉じて旗を塗りにし（`session.markReported`）、画面の上にトースト（「通報しました。運営が確かめます」／「このDropはもう通報しています」。4 秒、仮の値で `REPORTED_NOTICE_MS`）を出す。404 はシートを閉じて B4 を「このDropは空気に溶けました」に、401・403 `guidelines_required` などはログイン・A4 へ。403 `suspended` はシートの中に文言を出してボタンを押せなくし、通信の失敗・429・500 はシートの中に「通報できませんでした。少し待ってから試してください」を出して入力を残す。通報しても Drop は隠さない。通報できない状態（溶けた・通報済み・自分の Drop）で `?confirm=report` が開いていたら閉じる。
5. **投稿（C1、C2）**:
   - 地図の右下の投稿ボタンから、`?sheet=post` のシート（入力の段階）を開く。C1 を開いている間は、投稿ボタンを隠す（`src/components/map/map-overlays.tsx`、`src/components/post/post-sheet.tsx`）。
   - 下書き（本文・ハンドルネーム）は、ページを開いている間だけメモリに持つ（`src/lib/post/draft.ts`）。シートを閉じても A4 に移っても残り、投稿に成功したら消す。リロードすると消える。Drop の中身なので、`localStorage`・`sessionStorage` には書かない。401 でログインへ戻すときにも消す（同じ端末で別の人がログインしたときに見せないため）。
   - 本文は送るままの文字列（前後の空白と改行を含む）をコードポイントで数え、140 字を超えても打てるようにして、欄を赤くし「プレビューを見る」を押せなくする（`maxLength` は UTF-16 で数えるので使わない）。空白だけの本文は「本文なし」とみなす。ハンドルネームはニックネームと同じ検査（`checkNickname`）で、空欄なら `null` で送る。欄の中には `GET /v1/me` のニックネームを出す（`src/lib/post/validate.ts`）。
   - 置けない理由（位置情報の拒否、位置がない、オフライン、誤差が上限超え、キャンパス外）を、送る前にフロントで判定する。入力の段階では地図の状態の帯（FE-18）に、「書くことはできます。」を添えて出す。書くことは止めない（`src/lib/location/action-block.ts`。拾う（B3）・O2 を送る（FE-10）と共通）。誤差の上限は仮の値で 50m（backend の `LOCATION_MAX_ACCURACY_M` の既定値と同じ。`src/lib/location/config.ts`）。最終的な判定はサーバーが行う。
   - プレビュー（P2、`?sheet=post-preview`。`src/components/post/post-preview.tsx`）は全画面で、現在地を画面の高さの 65%（仮の値）の位置に合わせて追いかける。地図の上を覆って、ドラッグや拡大縮小を地図に届けず、「現在地へ」ボタンも隠す。
   - 長押しのボタン（`src/components/post/long-press-button.tsx`、判定は `src/lib/post/long-press.ts`）は、`pointerdown` から 800ms（仮の値）押し続けたら送る。`pointerdown` を経ない `click`（キーボード、読み上げ機能）のときは、確かめのモーダル（`?confirm=place`）を開く。タッチでは `pointerup` のあと click より先に `pointerleave` が来るので、離したあとの `pointerleave` は無視する。
   - 送信の状態と失敗の行き先は `src/components/map/map-overlays.tsx` と `src/lib/post/place.ts` で扱う（401 はログイン、403 `nickname_required`・`guidelines_required` は A4、400 は入力に戻す、そのほかは P2 で再送信）。送っている途中で閉じられても中断しない。
   - 落とす演出（C2、FE-14）は P2 で流す。段階の移り変わりは `src/lib/post/drop-motion.ts`（React に依存しない）、時間を数えるのは `src/hooks/use-drop-motion.ts`、カードとしずくの見え方は `src/lib/post/drop-targets.ts`、時間の値は `src/lib/post/config.ts`（仮の値。動きの長さも段階のタイマーも、ここから決める）。置けたら P2 を閉じずに演出を終え、`onLanded` で閉じて下書きを消す。演出の途中で P2 を離れたら、演出は出さずに同じ処理をする。
   - 送っている間は、Realtime で届いた新しい粒をレイヤーに出さない（`src/lib/map/marker-hold.ts`。`useMapContext` の `setMarkerHold`）。応答の `id` の粒は、演出の DOM の粒で出し、閉じるときにレイヤーへ戻す。`markers` は止めた粒も含む。
   - C1 を開いたら一度だけ、現在地をシートに隠れない部分の中央へ移す（`easeTo` の `offset`。`padding` は地図に残ってほかの移動までずれるので使わない）。地図とキャンパスの境界は `useMapContext`（`src/components/map/map-context.ts`）で使う。
   - 画像は約1080px・150KB前後に、音声は15秒・32kbpsに、アップロード前にブラウザで圧縮する。形式と上限は [uploads.md](./api/v1/uploads.md)（DEC-08）。
   - 画像は `canvas.toBlob` で `image/webp` を指定し、出てきた `Blob.type` が `image/webp` でなければ `image/jpeg` で書き出し直す（Safari は WebP を書き出せず PNG になる）。
   - 写真（FE-12）は、選んだときに縮めて下書きに持つ（`src/lib/post/image.ts`、欄は `src/components/post/photo-field.tsx`）。長い辺を 1080px にし、画質を 0.8 から下げながら、150KB 以下になった最初のものを使う（値は仮で `src/lib/post/config.ts`）。読み込めない・1MB を超えるときは、写真を付けない状態に戻して「写真を読み込めませんでした」を出す。撮影と選択は 1 つの `<input type="file" accept="image/*">` で行う（`capture` は付けない）。縮めている間は「プレビューを見る」を押せない。
   - 写真があれば、本文がなくても置ける（本文は `null` で送る）。長押しが満ちたら、`POST /v1/uploads` → 署名付きURLへ `PUT` → `POST /v1/drops` の順に送る（`src/lib/post/upload.ts`、`placeDraft`（`src/lib/post/place.ts`））。アップロードし終えた写真は、送り直すときにもう一度アップロードしない。アップロードの失敗は、置くときの失敗と同じ行き先にする。
   - 音声は `MediaRecorder.isTypeSupported` で `audio/webm;codecs=opus` を確かめ、使えなければ `audio/mp4` で録音する（iOS Safari が WebM で録音できるのは 18.4 から）。`audioBitsPerSecond` は 32000 を指定する。
   - 音声（FE-13）は、録音を止めたときに下書きに持つ（`src/lib/post/audio.ts`、欄は `src/components/post/audio-field.tsx`。写真と並べるのは `src/components/post/media-field.tsx`）。15 秒で自動で止める。シートが閉じられたとき・ページが裏に回ったときも止め、録れた分を残す。止めたらすぐにマイクを解放する。長さは録音を始めてから止めるまでの時間を測り、1〜15000 ミリ秒に収めて `audio_duration_ms` に送る。録れていない・512KB を超えるときは付けずに「録音できませんでした」を出す。マイクが拒否されたら「マイクが許可されていないため…」を、録音に対応していないブラウザ・マイクがない端末では「このブラウザでは録音できません」を、録音のボタンの代わりに出す（シートを開き直すと消える）。録音している間は「プレビューを見る」を押せない。「録り直す」で録音を始めたら、前の音声は外す。
   - 音声があれば、本文がなくても置ける。アップロードは写真、音声の順に 1 つずつ行い、`content_type` は録音した形式（`audio/webm` か `audio/mp4`）で申告する。
   - 音声の再生（P2 のカードと B4 の中身）は `src/components/ui/audio-player.tsx` で、再生ボタン・進み具合のバー・長さを並べる。長さは `<audio>` の `duration` ではなく `audio_duration_ms`（P2 では録音したときに測った値）を使う（Chrome で録音した WebM は `duration` が `Infinity` になることがあるため）。B4 の署名付きURLは、押されるまで読み込まない。
   - 署名付きURLへ直接アップロードする。
   - 上部の導線（`src/components/map/map-menu.tsx`）は、上端から 16px（`MAP_MENU_TOP_PX`）・高さ 44px で、左にロゴ、右に「拾ったDrop」「自分のDrop」と設定の歯車（44px、読み上げは「設定」）を白い札にまとめる（並びは仮）。押した方のタブで一覧を、歯車で設定（D3）を開く。P2・一覧・設定を開いている間は隠す。
6. **一覧（D1・D2）**:
   - 拾った Drop（D2、`?sheet=picked`）と自分の Drop（D1、`?sheet=mine`）は、地図の上 56px だけを残す高さ固定のシート（`Sheet` の `tall`）で開き、1 つのシートのタブで切り替える（`src/components/lists/list-sheet.tsx` の `LIST_TABS`。並びは「拾ったDrop」「自分のDrop」。タブを押したら `returnToSheet` で履歴を積まずに切り替える）。シートの枠は地図の上に常に付けておく `ListsSheet`（`src/components/lists/lists-sheet.tsx`）が 1 つだけ持ち、開いているタブの中身（`MineList`・`PickedList`）だけを付ける（タブを切り替えるたびに、シートが閉じて開き直さないように）。D1・D2 で共通の部品（残り寿命の印・行の見出しと残り寿命・距離の行・行のエラー・読み込み中・空のとき）は `src/components/lists/list-parts.tsx`、一覧の上の帯は `src/components/lists/list-band.tsx`。
   - 責務の分け方：中身の部品（`mine-list.tsx`・`picked-list.tsx`）は、いまの状態からどの部品を出すかだけを決める。位置・時刻・一覧・並び替え・帯は `src/hooks/use-list-view.ts` にまとめ、いつ読むか・削除は `src/hooks/use-drop-list.ts`、並び替えの状態は `src/hooks/use-list-sort.ts`。中身の並び（帯・読み込み中・空・件数と並び替え・行）は `src/components/lists/list-body.tsx`。知らせ（「このDropは空気に溶けました」）は、閉じても残してシートより前に出すため、`ListsSheet` がシートの外に出す（`src/components/ui/toast.tsx`）、行は `mine-row.tsx`・`picked-row.tsx`、削除の確かめは `delete-confirm.tsx`。React に依存しない判断（一覧で共通の形と行の文言は `src/lib/drop/list.ts`、D1 の通信と削除の失敗の行き先は `mine.ts`、D2 の通信は `picked.ts`、並べ方と距離の文言は `list-sort.ts`、どの帯を出すかは `list-band.ts`）は node のテストで確かめる。値は `src/lib/drop/list-config.ts`（仮の値）。
   - 一覧の状態は React の外のストア（`src/lib/drop/list-store.ts`）に持ち、D1・D2 でそれぞれページ全体で 1 つだけ作る（`use-drop-list.ts` の `myDropsSource`・`pickedDropsSource`。削除は D1 だけ）。閉じてもタブを切り替えても残し（開き直したとき・オフラインのときに出す）、`ListsSheet` が外れたら（ログインや A4 に移ったら）消す（`useClearDropListsOnLeave`）。
   - 開いたとき・B4 から一覧に戻ったとき・端末がつながったとき・画面が表に戻ったときに、D1 は `GET /v1/me/drops`、D2 は `GET /v1/me/catches` を読む。B4 が上に重なっている間は読まない（B4 で O2 を送って寿命が延びた・404 になったことを、戻ったときに一覧に映す）。地図に出している位置を渡して、25m（＋誤差）以内か（`in_range`）を判定してもらう。前に読もうとした位置から 10m（仮の値。`IN_RANGE_RELOAD_M`）動いたら、または位置なしで読んだあとに位置が分かったら、読み直す。オフラインのうちは読まない。
   - 非表示の Drop は API が返さないので、フロントで除かない（#225）。D2 も、拾った後に非表示になった・投稿者が消した Drop は返らない。D1 は表示名を出さない（すべて自分のため）。O2 の数は出さない。
   - 行は、左に地図の粒と同じ 4 段階の印、中身の見出し（本文がなければ「写真のDrop」「音声のDrop」「写真と音声のDrop」を補助の文字色で）、残り寿命（3 日以上は「日」、1 日以上は「日と時間」、1 時間以上は「時間」、それ未満は「分」。3 時間未満は警告の文字色）。本文があるときは、写真・音声の有無を印で添える。押すと B4（`?drop=<id>`）を開く。残り寿命は 1 分ごとに計算し直し、尽きた行は薄くしてからたたむ（0.4 秒）。
   - 現在地が分かるときは、行に距離を出す（10m 単位、最小「約 30m」、1km 以上は「1km 以上」。25m 以内（`in_range` が `true`）の物は「25m以内」）。寿命が短い順では「残り 9時間・約 60m」、近い順では「約 60m・残り 9時間」と、並べている方を先に出す。D2 は表示名をいつも先頭に付ける（「昼寝したい人・残り 9時間・約 60m」）。D2 の「いま25m以内か」も、この距離の場所の文字で示す（現在地が分からないときは出さず、一覧の上の帯で伝える）。
   - `in_range` が `true` で、オンラインの行だけに、行の右端のボタン（D1 は削除、D2 は「地図で見る」）のすぐ左に O2 ボタンを出す。送る処理は `useO2Sender`、見た目は `O2SendButton`（`size="small"`）と `O2Reason` で、行がそれぞれの置き場所を決める（`src/components/drop/o2-button.tsx`。中身のシートは、幅いっぱいの形にまとめた `O2Button` を使う）。押せない理由や失敗の文言は、行の下に出す。「25m以内」の札は出さない。送れたら行の寿命を書き換えて並べ直す。404 なら行を消して「このDropは空気に溶けました」を知らせる（3 秒。仮の値）。
   - 削除は行の右のボタンから、確かめのモーダル（`?confirm=delete`）を開いて行う。「やめる」にフォーカスを置く。確かめる行はメモリにだけ持つ（リロードではモーダルを開き直さない）。閉じたら消し、今の一覧にない行の確かめは出さない（閉じると履歴を戻るので、進むボタンで `?confirm=delete` がまた開くことがあるため）。ストアも、一覧にない行の削除は送らない。削除している途中は行を薄くして操作を止め、`DELETE /v1/drops/{id}` が 204 なら行をたたむ（0.2 秒）。403 `forbidden`・404 は行を消して「このDropは空気に溶けました」、401・403 `guidelines_required` などはログイン・A4 へ、そのほかは行の下に「削除できませんでした。少し待ってから試してください」を出す。「拾った人の一覧からも消えます」は、lists.md の未決事項が決まるまで書かない。
   - 一覧の上の帯は 1 つだけ出す。優先する順は、オフライン（前に読めた一覧を残し、「○分前に読み込んだ一覧です」）→ 読み込めない（エラーの帯と「もう一度読み込む」。一度も読めていなければ帯の下にボタン）→ 現在地が分からない（拒否・使えないブラウザ・取得できない。探している途中は出さない）。読み込み中は「読み込んでいます…」と、0.3 秒（仮の値）たってから行の形の灰色の箱を 3 つ出す。空のときは、D1 は「置いているDropはありません」と「Dropを置く」（C1 を開く）、D2 は「まだDropを拾っていません」と「地図に戻る」（一覧を閉じる）。
   - D2 の行を押すと、D2 の上に B4 を開く（離れていても中身を読める）。404（投稿者が消した・非表示・寿命が尽きた）なら B4 に「このDropは空気に溶けました」を出し、閉じて D2 に戻ったときの読み直しで行が消える（デザインキャンバスの「B4 は開かず、行を消してトースト」とは違う）。
   - D2 の「地図で見る」（行の右端のピン、44px）は、地図を粒へ動かす（拡大率はいまと 18 の大きいほう、粒は画面の上から 25%。どちらも仮の値で `VIEW_ON_MAP_MIN_ZOOM`・`VIEW_ON_MAP_TOP_RATIO`、カメラは `src/lib/map/view-on-map.ts`）。粒が地図にあれば、一覧を閉じてから `?drop=<id>` を開く（粒に輪が付き、B4 が出る。`useOverlay` の `closeSheetAndOpenDrop`。閉じるのは履歴を戻る処理なので、戻り終えてから開く。戻るボタンで地図に戻る）。粒が地図になければ（寿命が尽きた・読めていないなど）、地図を動かして一覧を閉じるだけにする。
   - 並び替え（`src/components/lists/sort-menu.tsx`、並べ方は `src/lib/drop/list-sort.ts`。D1・D2 で共通）は、件数の右の 3 本線のアイコン（44px）から、「寿命が短い順」「近い順」のメニューを開く。選んでいる方にチェックを付け、選ぶと閉じる。外を押す・もう一度アイコンを押す・Esc でも閉じる。読み込み中は押せず、空のときは出さない。開くたびに（タブを切り替えたときも）寿命が短い順から始める（選んだ順を覚えておくかは未決）。
   - 近い順は、`display_position`（ぼかした位置）と地図に出している位置の距離で、フロントで並べる。25m 以内（`in_range` が `true`）の物を先頭にする。選んだときの並びを保ち、開いている間は並べ直さない（押す前に行が動かないように）。選び直したら並べ直し、読み直して増えた行は後ろに付ける。現在地が分からないときは近い順を選べなくし（「現在地が分からないため選べません」）、近い順なら寿命が短い順に戻す。
7. **設定（D3）**:
   - `?sheet=settings` で、一覧と同じく地図の上 56px だけを残す高さ固定のシート（`Sheet` の `tall`）で開く（`src/components/settings/settings-sheet.tsx`）。開いている間は、上部の導線・状態の帯・O2 タンク・投稿ボタンを隠す。上に名前のカード、その下にガイドライン・ログアウトの行、アカウント削除は下に離して置く（デザインキャンバス「D3 設定（案B 名前のカード）」）。
   - 開くたびに `GET /v1/me` でニックネームを読み、この端末のセッション（`getClaims()` の `user_metadata`）から Discord の名前を読む（`src/hooks/use-settings.ts`）。読み直している間は前の値を出したままにし、一度も読めていなければカードと同じ高さの面を出す。読めなければエラーの知らせと「もう一度試す」、401 はログインへ戻す。
   - カードには、ニックネームと、Discord のロゴと Discord の名前を出す（メールアドレスは出さない）。名前は表示名（`custom_claims.global_name`）を優先し、なければユーザー名（`full_name`）、どちらもなければ「Discordでログイン中」とだけ出す（`src/lib/settings/discord.ts`。どのキーに入るかは Supabase Auth の Discord の実装からの推定）。
   - ニックネームの変更は、下に浮かぶモーダル（`?confirm=nickname`、`src/components/settings/nickname-dialog.tsx`）で行う。欄にはいまのニックネームを入れておき、右に字数（「n/16」）を出す。範囲外（空欄・空白だけ・17字以上）は欄を赤くして欄の下に理由を出し、保存を押せなくする（`src/lib/settings/nickname-form.ts`）。`PATCH /v1/me` が通ったらモーダルを閉じ、カードの名前を新しくして「ニックネームを変えました」を出す（3 秒。仮の値で `src/lib/settings/config.ts`）。400 は欄を赤く、通信の失敗・429・500 は欄の下に「保存できませんでした。少し待ってから試してください」を出して入力を残す。C1 のプレースホルダーは開くたびに `GET /v1/me` を読むので、何もしなくても新しい名前になる。
   - ガイドラインは、同じタブで `/guidelines` へ移るリンク（`<a>`）にする。`<Link>` は使わない（`useOverlay` の注意と同じ）。
   - ログアウトは確かめを出さない。この端末のセッションだけを消し（`signOutLocally`。終わるのは待たない）、投稿の下書きと O2 タンクの状態も消して A2 に戻し、「ログアウトしました」を出す（`src/components/onboarding/onboarding.tsx`）。
   - アカウント削除は、確かめのモーダル（`?confirm=delete-account`、`src/components/settings/delete-account-dialog.tsx`）で行う。消えるものを並べ、いまのニックネーム（なければ「削除」）を前後の空白を除いて入力すると押せる（`src/lib/settings/account.ts`）。削除している途中はボタンを「削除しています…」にし、Esc と「やめる」で閉じられなくする（Android の戻るボタンで閉じられても、通信は最後まで待つ）。`DELETE /v1/me` が 204・404 なら、ログアウトと同じように消して A1 に戻し、「アカウントを削除しました」を出す。401 はログインへ、通信の失敗・429・500 はモーダルの中に「削除できませんでした。少し待ってから試してください」を出す。「拾った人の一覧からも消えます」は、D1 と同じく lists.md の未決事項が決まるまで書かない。
   - 運営（`GET /v1/me` の `role` が `admin`）には、ガイドラインとログアウトの間に「管理画面」の行（「運営向け」の札付き）を出し、同じタブで `/admin` へ移る（`<a>`。デザインキャンバス「D3 設定（運営のとき）」）。利用停止中の帯（第2段階）は、そのタスクで足す。
   - ログアウト・削除のあとの知らせは、戻った先の画面の外に出す（`src/components/ui/toast.tsx`。一覧の知らせと共通）。
8. **ガイドライン（`/guidelines`）**:
   - `src/app/guidelines/page.tsx`。通信をしないサーバーコンポーネントで、静的に書き出す。ログインしていなくても読める（`src/proxy.ts` はセッションを更新するだけで、ログインへ送り返さない）。
   - 文面は A4 と共通の部品（`src/components/guidelines/guidelines-content.tsx`）で、`src/lib/guidelines/index.ts`（CON-01）から出す。見た目は A4 と同じ枠（`src/components/onboarding/onboarding-frame.tsx`）を使い、下に `/` へのリンク「AirDrop を開く」を置く。
9. **管理画面（`/admin`）**:
   - middlewareで丸ごと保護し、一般利用者向けのコードと分ける。`src/proxy.ts`（`src/lib/supabase/session.ts`）が、`/admin` とその下へのリクエストのときだけ、本人の `profiles.role` を supabase-js で読む（RLS で本人の行だけが読める）。運営でなければ（ログインしていない・読めないときも）、中身を返さずに `/` へ戻す。API も運営でなければ 403 `forbidden` を返すので、画面は 401・403 を受けたら `/` へ戻す。
   - 画面は `src/app/admin/page.tsx` と `src/components/admin/`（デザインキャンバス「F1 案A」）。幅 960px 以上では、通報の表と右の詳細パネル（幅 440px）にする。それより狭ければ、一覧 → 詳細の 2 画面にする（`ADMIN_WIDE_MIN_WIDTH_PX`、`src/lib/admin/config.ts`）。
   - 状態のタブ（未対応・問題なし・非表示・すべて。`?status=open|dismissed|actioned|all`、省略は未対応）と、選んでいる通報（`?report=<id>`）は URL に持つ。スマホで詳細を開くと履歴を積み、戻るボタンで一覧に戻る。PC で選び直したときは履歴を積まない。タブを替えたら前の一覧を捨てて読み直す。
   - 一覧は `GET /v1/admin/reports` の並び（新しい順）のまま、通報 1 件を 1 行にする。行には理由・補足・通報日時・表示名と中身の短い説明・Drop の状態の札・未対応の数を出す（`src/lib/admin/view.ts`）。非表示で未対応の通報が残っているものは、通報で自動で非表示になったものなので「非表示（自動）」の札にする（運営が非表示にすると、同じDropの未対応の通報はまとめて閉じるため）。
   - 詳細には、Drop の中身（写真は押すと全画面、音声は再生ボタン、本文）と、いまの一覧にある同じDropへの通報をまとめて出し、選んでいる 1 件を色で示す。残り寿命は一覧の API が返さないので出さない。署名付き URL が読めなければ、一覧を一度だけ読み直す。
   - 詳細の下に操作を置く。左に「問題なし」、右に主の「非表示にする」、その下の中央に赤い文字の「このDropを削除」（`src/components/admin/report-actions.tsx`、文言と結果の扱いは `src/lib/admin/actions.ts`）。通報で自動で非表示になっているときは「問題なし・戻す」「非表示のままにする」と書き、黄色の帯で「通報が n 件になり、自動で隠れています。…」を出す。非表示・問題なしは未対応のタブだけで出し、ほかのタブでは削除だけを出す（対応済みの通報には 409 が返るため）。
   - 表示中のDropの「問題なし」（`dismiss`）は、選んでいる通報 1 件だけを一覧から外し、同じDropのほかの行の未対応の数を 1 つ減らす。非表示（`hide`）・削除・「問題なし・戻す」は、同じDropの行をまとめて外す。送っている間は押したボタンを「…しています」にし、その Drop の 3 つの操作を止める（ほかの行は触れる）。
   - 204 なら行を外して「非表示にしました」「問題なしにしました」「削除しました」を出す（3 秒。仮の値で `ADMIN_NOTICE_MS`）。409 `already_resolved` はその行を外して「すでに対応されていました」を出し、一覧を読み直す。404 は同じDropの行を外して「このDropはもうありません」。401・403 は `/` へ戻す。そのほか（通信の失敗・429・500 など）は操作の上に「できませんでした。少し待ってから試してください」を出す。外した行を選んでいたら、スマホは一覧に戻り、PC は詳細パネルを空にする。
   - 削除は、確かめのモーダル（`?confirm=delete`、`src/components/admin/delete-drop-dialog.tsx`）で行う。表示名と中身の短い説明、「写真と音声、このDropへの通報の記録も消えます。元に戻せません。投稿者には知らせません」を出し、「やめる」にフォーカスを置く。確かめる通報はメモリにだけ持ち、リロードではモーダルを開き直さない。削除している途中は「削除しています…」にして閉じられなくし、終わったらモーダルを閉じる。
   - 読み直しは、スマホは一覧の先頭で下に引っぱる（`src/lib/admin/pull-refresh.ts`。距離は仮の値）、PC は「読み込み直す」のボタン。0 件のときは「未対応の通報はありません」などと「読み込み直す」を出す。読み直している間は前の一覧を残す。読めなければエラーの知らせを出し、一度も読めていなければ「もう一度読み込む」を出す。

---

## 3. 非機能要件・守るべき決まり

- **Next.jsのAPIルート（`/api/...`）は作らない**。Next.jsのサーバーでGoへの通信を中継しない（リクエストが倍になり、無料枠を早く使い切るため）。
- **Dropの中身をsupabase-jsで読まない**。supabase-jsで読むのは `drop_markers`・`campus`・自分の `profiles` だけ。
- **戻るボタン**：シートを開くときにクエリを変え、Androidの戻るボタンやスワイプでシートだけを閉じられるようにする。
- **アニメーション**：motion を使う。演出は最初は簡易版で作り、仕上げは別のタスクとして後から足す。
- **HTTPS**：スマホの位置情報はHTTPSでないと使えないので、開発環境もHTTPSで用意する（OPS-02）。
- APIの `detail` は利用者に見せない。エラーの詳細を `console` に出さない（[logging-and-errors.md](./logging-and-errors.md)）。
- 配信はCloudflare Workers（OpenNext）で、標準URL（`https://air-drop-frontend.<アカウントのサブドメイン>.workers.dev`。ワーカー名は `wrangler.jsonc` の `name`）で公開する。`frontend/` かデプロイのワークフロー自身を変えたコミットが main に入ると、`.github/workflows/frontend-deploy.yaml` が `npm run deploy` でビルドとデプロイを行う（OPS-02）。手動では Actions の `workflow_dispatch` から実行できる。

---

## 4. 必要な環境変数（Frontend）

環境変数の名前は次のとおりです（OPS-05）。環境ごとの設定先と GitHub に登録するものは [environment-variables.md](./environment-variables.md)、ローカル用の例はリポジトリ直下の `.env.example` にあります。

| 設定                                                         | 説明                                                                                    |
| :----------------------------------------------------------- | :-------------------------------------------------------------------------------------- |
| SupabaseのプロジェクトURL（`NEXT_PUBLIC_SUPABASE_URL`）      | supabase-js・`@supabase/ssr` の接続先                                                   |
| Supabaseの公開キー（`NEXT_PUBLIC_SUPABASE_PUBLISHABLE_KEY`） | クライアントから使うキー（publishable key、`sb_publishable_…`）                         |
| APIのURL（`NEXT_PUBLIC_API_URL`）                            | Cloud Runの標準URL（`*.run.app`）。ローカルではGoのURL                                  |
| サイトのURL（`NEXT_PUBLIC_SITE_URL`）                        | フロントの標準URL（`*.workers.dev`）。OAuthの戻り先（`/auth/callback`）の組み立てに使う |

`NEXT_PUBLIC_` で始まる値はビルド時に埋め込まれるので、公開環境ではビルド時に渡します。未設定時の `http://localhost:8080` はローカル用の既定値です。公開環境ではCloud RunのURLを必ずビルド時に設定します。開発環境と本番環境は分けないので、公開環境は1つです。URLをコードに書かず、必ず環境変数から読みます（[api/README.md](./api/README.md#1-urlの方針)）。

---

## 5. 開発・検証コマンド

Node.jsは24を使います。コマンドは `frontend/` で実行します。

| 目的                           | コマンド                                                                                                    |
| :----------------------------- | :---------------------------------------------------------------------------------------------------------- |
| 依存のインストール             | `npm ci`                                                                                                    |
| APIの型・Fetch関数の生成       | `npm run generate:api`（先に `backend/` でOpenAPIを生成）                                                   |
| 地図のスタイルの生成           | `npm run generate:map-style`（OpenFreeMap から取得する）                                                    |
| 起動                           | `npm run dev`。backend とまとめて起動するときは、リポジトリ直下で `docker compose up --build`（README参照） |
| 型チェック                     | `npm run typecheck`                                                                                         |
| Lint                           | `npm run lint`                                                                                              |
| 整形チェック                   | `npm run format:check`                                                                                      |
| テスト                         | `npm test`（Vitest）                                                                                        |
| ビルド                         | `npm run build`                                                                                             |
| Workers ランタイムでの preview | `npm run preview`                                                                                           |

Node.js は24系を使います。`frontend/package.json`、開発用 [`Dockerfile.dev`](../frontend/Dockerfile.dev)、`.github/workflows/frontend.yaml` で同じメジャー版に揃えます。CIでは `frontend/` かワークフロー自身を変えたPRとmainへのpushで、型チェック、Lint、整形チェック、テスト、ビルドを行います。デプロイは別のワークフロー（`frontend-deploy.yaml`）で、mainへのpushのときだけ行います。
