// Package acceptance は、API-01〜API-11 の受け入れテストを持つ。
//
// 仕様書（docs/api/README.md、docs/api/v1/*.md、docs/db.md）を正として、実装より先に書いたテスト。
// 各 API の PR は、そのタスク ID の受け入れテストがすべて通ることを完了条件にする。
//
// テストはビルドタグ acceptance を付けたファイルにあり、普段の go test ./... と CI では動かない。
// 実行するときは、DATABASE_URL（開発用 Supabase）を環境変数に入れて、backend/ で次のように実行する。
//
//	go test -tags acceptance ./acceptance/                    # すべて
//	go test -tags acceptance ./acceptance/ -run '^TestAPI04_' # API-04 だけ
//
// しくみ（詳しくは README.md）:
//   - サーバー全体のハンドラーをプロセスの中で組み立て、httptest で HTTP を呼ぶ（buildHandler）。
//   - DB はテストごとのトランザクション（testutil.NewTx）で、最後に必ずロールバックする。
//     開発用 Supabase は公開環境と共有なので、テストのデータを残さない。
//   - JWT は testutil.NewIssuer で発行する。Storage と Auth の管理 API は、偽の Supabase（fakeSupabase）が受ける。
//   - テストの前提（同意、ニックネーム、Drop、拾った記録、通報など）は DB に直接作り、
//     テストする API 以外の API に頼らない。そのため、API ごとに単独で実行できる。
package acceptance
