package testutil

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// テストで使う位置。実在の利用者の位置ではない。
// キャンパスの中央付近で、supabase/data/campus-boundary.geojson の境界から 100m 以上内側にある。
const (
	CampusCenterLat = 35.5667
	CampusCenterLng = 139.4025
)

// MetersPerDegreeLat は、緯度1度あたりのおおよその距離（m）。テストの位置を南北にずらすのに使う。
const MetersPerDegreeLat = 111_320

// DropBodyText と DropDisplayName は、CreateDrop が作る Drop の本文と表示名。
const (
	DropBodyText    = "テストの本文"
	DropDisplayName = "テストの名札"
)

// DropSpec は、CreateDrop で作る Drop。ゼロ値の項目は既定値になる。
type DropSpec struct {
	// Author は投稿者（CreateUser の ID）。必須。
	Author pgtype.UUID
	// Lat・Lng は正確な位置。ゼロ値なら CampusCenterLat・CampusCenterLng。
	Lat, Lng float64
	// DisplayLat・DisplayLng はぼかした位置。ゼロ値なら正確な位置と同じ。
	DisplayLat, DisplayLng float64
	// ExpiresIn は、今から寿命が尽きるまで。ゼロ値なら 5 時間。負なら寿命が尽きている。
	ExpiresIn time.Duration
	// Hidden が true なら、非表示（status = 'hidden'）にする。
	Hidden bool
	// ImagePath・AudioPath は、画像・音声の Storage のパス。空ならなし。音声があれば AudioDurationMS も入れる。
	ImagePath, AudioPath string
	AudioDurationMS      int32
}

// CreateDrop は、spec の Drop を tx に作り、その ID を返す。本文（DropBodyText）は必ず入れる。
// 寿命は Go の時刻から計算する（トランザクションの中の now() は、テストの開始時刻のまま変わらないため）。
func CreateDrop(t testing.TB, tx pgx.Tx, spec DropSpec) uuid.UUID {
	t.Helper()
	if !spec.Author.Valid {
		t.Fatal("testutil: CreateDrop needs Author")
	}
	if spec.Lat == 0 && spec.Lng == 0 {
		spec.Lat, spec.Lng = CampusCenterLat, CampusCenterLng
	}
	if spec.DisplayLat == 0 && spec.DisplayLng == 0 {
		spec.DisplayLat, spec.DisplayLng = spec.Lat, spec.Lng
	}
	if spec.ExpiresIn == 0 {
		spec.ExpiresIn = 5 * time.Hour
	}
	status := "active"
	if spec.Hidden {
		status = "hidden"
	}
	var image, audio pgtype.Text
	var duration pgtype.Int4
	if spec.ImagePath != "" {
		image = pgtype.Text{String: spec.ImagePath, Valid: true}
	}
	if spec.AudioPath != "" {
		audio = pgtype.Text{String: spec.AudioPath, Valid: true}
		duration = pgtype.Int4{Int32: spec.AudioDurationMS, Valid: true}
	}
	var id pgtype.UUID
	err := tx.QueryRow(context.Background(), `
		insert into public.drops (author_id, display_name, location, display_location, body_text,
		                          image_path, audio_path, audio_duration_ms, status, hidden_at, expires_at)
		values ($1, $2,
		        extensions.st_setsrid(extensions.st_makepoint($3, $4), 4326)::extensions.geography,
		        extensions.st_setsrid(extensions.st_makepoint($5, $6), 4326)::extensions.geography,
		        $7, $8, $9, $10, $11, case when $11 = 'hidden' then now() end, $12)
		returning id`,
		spec.Author, DropDisplayName, spec.Lng, spec.Lat, spec.DisplayLng, spec.DisplayLat, DropBodyText,
		image, audio, duration, status, time.Now().Add(spec.ExpiresIn),
	).Scan(&id)
	if err != nil {
		t.Fatalf("testutil: insert drops: %v", err)
	}
	return id.Bytes
}

// RequireCampus は、開発用 Supabase に campus の行があることを確かめる。ないと位置の確認がすべて out_of_campus になる。
func RequireCampus(t testing.TB, tx pgx.Tx) {
	t.Helper()
	var n int
	if err := tx.QueryRow(context.Background(), `select count(*) from public.campus`).Scan(&n); err != nil {
		t.Fatalf("testutil: count campus: %v", err)
	}
	if n == 0 {
		t.Fatal("開発用 Supabase に campus の行がありません（supabase/data/campus-boundary.geojson を投入してください）")
	}
}
