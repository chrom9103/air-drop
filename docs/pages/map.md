# 地図と拾う流れ（B1〜B4）

ログイン後に `/` で表示するメインの地図と、光の粒をタップしたときの画面です。すべてMVPに入ります。

---

## B1 地図（メイン）

### 概要
キャンパスの外側に白を重ねて薄くし、キャンパスの範囲を目立たせます（[design/visual-design.md](../design/visual-design.md)）。地図はどの状態でも見られるようにします。

### 表示するもの
- 自分の位置、**誤差の円**、**半径25mの円**
- 光の粒（Drop）。大きさと濃さは残り寿命の4段階で決める（[requirements.md](../requirements.md#31-光の粒drop)）
- O2タンク（隅に常に表示。数字は出さず水位で見せる。100%で光る）
- 投稿ボタン（C1へ）
- 「拾ったDrop」（D2）と「自分のDrop」（D1）への導線、設定（D3）

### 主要要件
- 地図はMapLibre GL JS ＋ OpenFreeMap。Next.jsでは `next/dynamic` の `ssr: false` で読み込む。
- 地図に `© OpenStreetMap contributors` を表示する（境界データの出典。ODbL）。
- キャンパスの範囲は、supabase-jsで `campus` を直接読む。
- 光の粒は、supabase-jsで `drop_markers` を取得し、Realtimeで購読する。追加・更新・削除をそのまま地図に反映する。
- 寿命が尽きたときに削除が届くまでの数分の遅れは、フロントが `expires_at` を見て先に消すことで補う。
- 見た目が小さくても、タップできる範囲は最低44px程度を確保する。
- タンクの水位は `GET /v1/me` の `o2.ready_at` から計算し、アニメーションさせる。

### 仕様API
- `GET /v1/me`（[api/v1/me.md](../api/v1/me.md#get-v1me)）

### 関連DB
- `campus`、`drop_markers`（supabase-jsで直接読む。[db.md](../db.md#3-rlsとrealtime)）

---

## B2 範囲外のプレビュー

### 概要
25mより遠い粒をタップしたときの表示です。

### 主要要件
- おおよその距離と方角だけを表示する。中身や残り寿命は出さない。
- 距離と方角は、`drop_markers` のぼかした位置と、自分の現在地から計算する。

### 仕様API
なし

---

## B3 拾う

### 概要
25m以内の粒をタップして開く演出です（最初は簡易版）。拾ったDropはD2に追加されます。

### 操作
1. 25m以内（自分の誤差の円がDropの25m圏と重なる）の粒をタップする。
2. 現在地を付けて `POST /v1/drops/{id}/catch` を呼ぶ。
3. 成功したら演出を挟んでB4を表示する。422のときは `code` に応じた文言を出す（[api/README.md](../api/README.md#5-エラーコードと画面表示)）。

### 仕様API
- `POST /v1/drops/{id}/catch`（[api/v1/drops.md](../api/v1/drops.md#post-v1dropsidcatch)）

### 関連DB
- `catches`

---

## B4 Dropの中身

### 概要
拾ったDropの中身を表示します。D1・D2から開いたときも同じ画面です。

### 表示するもの
- 写真・テキスト・音声
- 残り寿命
- 表示名（`display_name`。ハンドルネーム、なければ投稿時のニックネーム）
- O2ボタン（押せないときは理由を表示。[README.md](./README.md#31-o2ボタンb4d1d2共通)）
- 通報ボタン（自分のDropでは隠す。`is_mine` で判定）

O2の数は出しません。

### 主要要件
- 画像・音声は署名付きURLで読む。期限が切れたら `GET /v1/drops/{id}` を呼び直して新しいURLをもらう。
- 開いている途中で寿命が尽きたら、「このDropは空気に溶けました」と表示する。

### 仕様API
- `POST /v1/drops/{id}/catch`、`GET /v1/drops/{id}`（[api/v1/drops.md](../api/v1/drops.md)）
- `POST /v1/drops/{id}/o2`
- `POST /v1/drops/{id}/reports`（通報。FE-19）

### 関連DB
- `drops`（Go経由でのみ読む）
