// API の code から画面に出す固定文言を決める（docs/api/README.md §5）。
// 画面には detail・errors・応答の本文を出さず、この対応表の文言だけを使う。
// 文言は「案」のため、画面仕様が確定したら差し替える。

const MESSAGES = new Map<string, string>([
  ["invalid_request", "入力内容を確認してください"],
  ["unauthorized", "ログインし直してください"],
  ["guidelines_required", "ガイドラインへの同意が必要です"],
  ["nickname_required", "ニックネームを設定すると投稿できます"],
  ["suspended", "この操作はできません"],
  ["forbidden", "この操作はできません"],
  ["not_found", "このDropは空気に溶けました"],
  ["tank_not_full", "タンクが満タンになると送れます"],
  ["already_reported", "このDropはもう通報しています"],
  // 「あと○分」の表示は、残り時間を算出する仕様が決まってから追加する（docs/api/README.md §5）。
  ["low_accuracy", "位置がはっきりしません。窓際か屋外で試してください"],
  ["out_of_campus", "相模原キャンパスの中で使えます"],
  ["out_of_range", "近くに行くと送れます／近くに行くと拾えます"],
  ["position_rejected", "位置がはっきりしません。少し待ってから試してください"],
  ["rate_limited", "少し待ってから試してください"],
  ["internal_error", "少し待ってから試してください"],
  ["network_error", "通信できませんでした。少し待ってから試してください"],
]);

const FALLBACK_MESSAGE = "エラーが起きました。少し待ってから試してください";

export function getErrorMessage(code: string | undefined): string {
  if (code === undefined) {
    return FALLBACK_MESSAGE;
  }
  return MESSAGES.get(code) ?? FALLBACK_MESSAGE;
}
