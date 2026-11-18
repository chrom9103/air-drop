//go:build acceptance

package acceptance

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/chrom9103/air-drop/backend/internal/testutil"
)

// テストの前提は、テストする API を通さず DB に直接作る。テストのトランザクションの中なので、最後に消える。
// 個人情報に当たる値は入れない（ニックネームや本文は、テスト用と分かる固定の文字列にする）。

// campusGeoJSONPath は、キャンパスの境界のデータ（backend/acceptance から見た相対パス）。
var campusGeoJSONPath = filepath.Join("..", "..", "supabase", "data", "campus-boundary.geojson")

// user は、テスト用の利用者。
type user struct {
	ID string
	// Bearer は、Authorization ヘッダーの値（"Bearer <JWT>"）。
	Bearer string
}

type userSpec struct {
	noProfile bool
	agreed    bool
	nickname  string
	admin     bool
}

// userOption は、newUser で作る利用者の状態を決める。
type userOption func(*userSpec)

// withoutProfile は、auth.users の行だけを作り、profiles の行を作らない（初めてログインした利用者）。
func withoutProfile() userOption { return func(s *userSpec) { s.noProfile = true } }

// agreed は、ガイドラインに同意済みにする。
func agreed() userOption { return func(s *userSpec) { s.agreed = true } }

// withNickname は、ニックネームを設定済みにする。
func withNickname(name string) userOption { return func(s *userSpec) { s.nickname = name } }

// poster は、同意済みでニックネームも設定済みにする（Drop を置ける）。
func poster(name string) userOption {
	return func(s *userSpec) { s.agreed = true; s.nickname = name }
}

// asAdmin は、管理者（profiles.role = 'admin'）にする。
func asAdmin() userOption { return func(s *userSpec) { s.admin = true } }

// newUser は、テスト用の利用者を作り、その人のトークンを発行する。何も指定しなければ、
// profiles はあるが未同意・ニックネーム未設定・タンクは満タンの利用者になる。
func (h *harness) newUser(opts ...userOption) user {
	h.t.Helper()
	var s userSpec
	for _, o := range opts {
		o(&s)
	}

	var u user
	if s.noProfile {
		u.ID = testutil.CreateAuthUser(h.t, h.tx).String()
	} else {
		u.ID = testutil.CreateUser(h.t, h.tx).String()
		if s.agreed {
			h.exec(`update public.profiles set guidelines_agreed_at = now() where id = $1::uuid`, u.ID)
		}
		if s.nickname != "" {
			h.exec(`update public.profiles set nickname = $2 where id = $1::uuid`, u.ID, s.nickname)
			h.addSensitive(s.nickname)
		}
		if s.admin {
			h.exec(`update public.profiles set role = 'admin' where id = $1::uuid`, u.ID)
		}
	}
	u.Bearer = h.bearer(u.ID)
	h.addSensitive(u.Bearer)
	return u
}

// exec は、テストのトランザクションで SQL を実行する。
func (h *harness) exec(sql string, args ...any) {
	h.t.Helper()
	if _, err := h.tx.Exec(context.Background(), sql, args...); err != nil {
		h.t.Fatalf("前提の SQL に失敗しました: %v", err)
	}
}

// queryRow は、テストのトランザクションで 1 行を読む。
func (h *harness) queryRow(sql string, args ...any) pgx.Row {
	return h.tx.QueryRow(context.Background(), sql, args...)
}

// count は、件数を返す SQL（select count(*) ...）を実行する。
func (h *harness) count(sql string, args ...any) int {
	h.t.Helper()
	var n int
	if err := h.queryRow(sql, args...).Scan(&n); err != nil {
		h.t.Fatalf("件数を数えられません: %v", err)
	}
	return n
}

// dbNow は、DB の now() を返す。トランザクションの中では now() が変わらない。
func (h *harness) dbNow() time.Time {
	h.t.Helper()
	var now time.Time
	if err := h.queryRow(`select now()`).Scan(&now); err != nil {
		h.t.Fatalf("now() を読めません: %v", err)
	}
	return now
}

// requireTable は、テーブルがあることを確かめる。なければ、どのタスクのマイグレーションが要るかを示して失敗させる。
func (h *harness) requireTable(table, task string) {
	h.t.Helper()
	var exists bool
	if err := h.queryRow(`select to_regclass($1) is not null`, "public."+table).Scan(&exists); err != nil {
		h.t.Fatalf("テーブル %s を確かめられません: %v", table, err)
	}
	if !exists {
		h.t.Fatalf("テーブル %s がありません。%s のマイグレーションを開発用 Supabase に適用してください", table, task)
	}
}

// ensureCampus は、campus の行がなければ境界のデータから作り、テストの点が内側・外側にあることを確かめる。
func (h *harness) ensureCampus() {
	h.t.Helper()
	h.requireTable("campus", "DB-03")
	if h.count(`select count(*) from public.campus where id = 1`) == 0 {
		raw, err := os.ReadFile(campusGeoJSONPath)
		if err != nil {
			h.t.Fatalf("キャンパスの境界のデータを読めません: %v", err)
		}
		var fc struct {
			Features []struct {
				Properties struct {
					Name string `json:"name"`
				} `json:"properties"`
				Geometry json.RawMessage `json:"geometry"`
			} `json:"features"`
		}
		if err := json.Unmarshal(raw, &fc); err != nil || len(fc.Features) == 0 {
			h.t.Fatalf("キャンパスの境界のデータの形が違います: %v", err)
		}
		h.exec(`insert into public.campus (id, name, boundary)
			values (1, $1, extensions.st_geomfromgeojson($2)::extensions.geography)`,
			fc.Features[0].Properties.Name, string(fc.Features[0].Geometry))
	}

	var centerIn, speedToIn, outsideIn bool
	err := h.queryRow(`select
			extensions.st_covers(boundary, extensions.st_setsrid(extensions.st_makepoint($1, $2), 4326)::extensions.geography),
			extensions.st_covers(boundary, extensions.st_setsrid(extensions.st_makepoint($3, $4), 4326)::extensions.geography),
			extensions.st_covers(boundary, extensions.st_setsrid(extensions.st_makepoint($5, $6), 4326)::extensions.geography)
		from public.campus where id = 1`,
		campusCenter.Lng, campusCenter.Lat, speedTo.Lng, speedTo.Lat, outsideCampus.Lng, outsideCampus.Lat,
	).Scan(&centerIn, &speedToIn, &outsideIn)
	if err != nil {
		h.t.Fatalf("キャンパスの範囲を確かめられません: %v", err)
	}
	if !centerIn || !speedToIn || outsideIn {
		h.t.Fatalf("テストの点がキャンパスの内外と合いません（中心が内側 = %v、北へ 150m が内側 = %v、外の点が内側 = %v）。positions_test.go を見直してください",
			centerIn, speedToIn, outsideIn)
	}
}

// dropSpec は、DB に直接作る Drop の中身。ゼロ値の項目は既定の値になる。
type dropSpec struct {
	Author user
	// At は、正確な位置（location）。ゼロ値なら campusCenter。
	At latLng
	// DisplayAt は、ぼかした位置（display_location）。ゼロ値なら At から北へ 3m。
	DisplayAt latLng
	// DisplayName は、表示名。空なら「受け入れテストの表示名」。
	DisplayName string
	// BodyText は、本文。空で、画像も音声もなければ「受け入れテストの本文」。
	BodyText        string
	ImagePath       string
	AudioPath       string
	AudioDurationMS int
	// Hidden は、非表示（status = 'hidden'）にする。
	Hidden bool
	// ExpiresIn は、今から寿命が尽きるまでの時間。ゼロ値なら 24 時間、負なら寿命が尽きている。
	ExpiresIn time.Duration
}

const (
	defaultDisplayName = "受け入れテストの表示名"
	defaultBodyText    = "受け入れテストの本文"
)

// insertDrop は、Drop を DB に直接作り、その ID を返す。
func (h *harness) insertDrop(s dropSpec) string {
	h.t.Helper()
	if s.At == (latLng{}) {
		s.At = campusCenter
	}
	if s.DisplayAt == (latLng{}) {
		s.DisplayAt = s.At.north(3)
	}
	if s.DisplayName == "" {
		s.DisplayName = defaultDisplayName
	}
	if s.BodyText == "" && s.ImagePath == "" && s.AudioPath == "" {
		s.BodyText = defaultBodyText
	}
	if s.ExpiresIn == 0 {
		s.ExpiresIn = 24 * time.Hour
	}
	status := "active"
	if s.Hidden {
		status = "hidden"
	}
	h.addSensitive(s.DisplayName, s.BodyText)

	var id string
	err := h.queryRow(`
		insert into public.drops (author_id, display_name, location, display_location,
			body_text, image_path, audio_path, audio_duration_ms, status, hidden_at, expires_at)
		values ($1::uuid, $2,
			extensions.st_setsrid(extensions.st_makepoint($3, $4), 4326)::extensions.geography,
			extensions.st_setsrid(extensions.st_makepoint($5, $6), 4326)::extensions.geography,
			nullif($7, ''), nullif($8, ''), nullif($9, ''), nullif($10::int, 0),
			$11::text, case when $11::text = 'hidden' then now() end,
			now() + make_interval(secs => $12::double precision))
		returning id::text`,
		s.Author.ID, s.DisplayName, s.At.Lng, s.At.Lat, s.DisplayAt.Lng, s.DisplayAt.Lat,
		s.BodyText, s.ImagePath, s.AudioPath, s.AudioDurationMS, status, s.ExpiresIn.Seconds(),
	).Scan(&id)
	if err != nil {
		h.t.Fatalf("前提の Drop を作れません: %v", err)
	}
	return id
}

// insertCatch は、u が Drop を拾った記録を DB に直接作る。
func (h *harness) insertCatch(u user, dropID string) {
	h.t.Helper()
	h.requireTable("catches", "DB-06")
	h.exec(`insert into public.catches (user_id, drop_id) values ($1::uuid, $2::uuid)`, u.ID, dropID)
}

// insertReport は、通報を DB に直接作り、その ID を返す。status は open・dismissed・actioned のどれか。
func (h *harness) insertReport(dropID string, reporter user, status string) int64 {
	h.t.Helper()
	h.requireTable("reports", "DB-07")
	var id int64
	err := h.queryRow(`
		insert into public.reports (drop_id, reporter_id, reason, detail, status)
		values ($1::uuid, $2::uuid, $3, '受け入れテストの補足', $4)
		returning id`, dropID, reporter.ID, provisionalReportReason, status).Scan(&id)
	if err != nil {
		h.t.Fatalf("前提の通報を作れません: %v", err)
	}
	return id
}

// emptyTank は、u の O2 タンクを空にする（今 O2 を送ったことにする）。
func (h *harness) emptyTank(u user) {
	h.t.Helper()
	h.exec(`update public.profiles set o2_last_used_at = now() where id = $1::uuid`, u.ID)
}

// usedTankAgo は、u が d 前に O2 を送ったことにする。
func (h *harness) usedTankAgo(u user, d time.Duration) {
	h.t.Helper()
	h.exec(`update public.profiles set o2_last_used_at = now() - make_interval(secs => $2::double precision)
		where id = $1::uuid`, u.ID, d.Seconds())
}

// forgetLastPosition は、u の直前の位置を消す。続けて別の位置を送っても、移動速度の確認に引っかからないようにする
// （テストでは続けてリクエストを送るので、移動にかかった時間がほぼ 0 になるため）。
func (h *harness) forgetLastPosition(u user) {
	h.t.Helper()
	h.requireTable("user_last_positions", "DB-08")
	h.exec(`delete from public.user_last_positions where user_id = $1::uuid`, u.ID)
}

// setLastPosition は、u が at に p（誤差 accuracyM）にいたことにする（user_last_positions）。
// 移動速度の確認では、サーバーは今の時刻に Go の時刻を使う（トランザクションの中で now() が変わらないため）。
// そのため at には、DB の now() ではなく Go の時刻をもとにした値を渡す。
func (h *harness) setLastPosition(u user, p latLng, accuracyM float64, at time.Time) {
	h.t.Helper()
	h.requireTable("user_last_positions", "DB-08")
	h.exec(`insert into public.user_last_positions (user_id, location, accuracy_m, recorded_at)
		values ($1::uuid, extensions.st_setsrid(extensions.st_makepoint($2, $3), 4326)::extensions.geography, $4, $5)
		on conflict (user_id) do update
		set location = excluded.location, accuracy_m = excluded.accuracy_m, recorded_at = excluded.recorded_at`,
		u.ID, p.Lng, p.Lat, accuracyM, at)
}

// lastPositionIs は、u の直前の位置（user_last_positions）が p から 0.5m 以内かを返す。
func (h *harness) lastPositionIs(u user, p latLng) bool {
	h.t.Helper()
	return h.count(`select count(*) from public.user_last_positions
		where user_id = $1::uuid
		and extensions.st_dwithin(location, extensions.st_setsrid(extensions.st_makepoint($2, $3), 4326)::extensions.geography, 0.5)`,
		u.ID, p.Lng, p.Lat) == 1
}

// withPosition は、直前の位置を消してから、位置を送るリクエストを u として送る。
func (h *harness) withPosition(u user, method, path string, body any) response {
	h.t.Helper()
	h.forgetLastPosition(u)
	return h.as(u, method, path, body)
}

// dropExpiresAt は、Drop の expires_at を返す。
func (h *harness) dropExpiresAt(id string) time.Time {
	h.t.Helper()
	var at time.Time
	if err := h.queryRow(`select expires_at from public.drops where id = $1::uuid`, id).Scan(&at); err != nil {
		h.t.Fatalf("Drop の expires_at を読めません: %v", err)
	}
	return at
}

// dropExists は、Drop の行があるかを返す。
func (h *harness) dropExists(id string) bool {
	h.t.Helper()
	return h.count(`select count(*) from public.drops where id = $1::uuid`, id) == 1
}

// newUUID は、ランダムな UUID（v4）を返す。
func newUUID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// storagePath は、u のフォルダのファイルのパス（<user_id>/<uuid>.<拡張子>）を返す。
func storagePath(u user, ext string) string {
	return u.ID + "/" + newUUID() + "." + ext
}
