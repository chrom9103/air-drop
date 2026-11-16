// ガイドラインの仮の設定値と仮の文面。
// DEC-07（通報の理由と自動非表示の件数）と CON-01（文面）が決まるまでの仮の値で、確定ではない。
// 決まったら、この中身を確定した内容に置き換え、docs/requirements.md・db.md の未決事項にチェックを付ける。

// 通報の理由の仮の選択肢（reports.reason の候補）。
export const PROVISIONAL_REPORT_REASONS = [
  "特定の人を指している",
  "個人情報を含んでいる",
  "宣伝・迷惑な投稿",
  "その他",
] as const;

// 未対応の通報がこの件数に達したら、自動で非表示にする（仮。例として要件に書かれた件数）。
export const PROVISIONAL_AUTO_HIDE_REPORT_COUNT = 3;

// 仮の文面。A4 と /guidelines で使う（CON-01 で確定する）。
export const PROVISIONAL_GUIDELINES: readonly string[] = [
  "特定の人を指す投稿はしないでください。名前・顔・所属などから、誰のことかが分かる書き方を含みます。",
  "通報されたDropは、一定の件数がそろうと自動で非表示になります（仮：3件）。運営が内容を確認し、対応します。",
] as const;
