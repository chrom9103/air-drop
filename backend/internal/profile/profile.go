// Package profile は、利用者の profiles の行（型と規則）と、DB への読み書きを持つ（docs/db.md）。
// 認証・認可（internal/auth）や各エンドポイント（internal/me など）は、行の扱いをここに任せる。
package profile

import (
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/chrom9103/air-drop/backend/internal/database/sqlcgen"
)

// 利用者の権限（profiles.role）。
const (
	RoleUser  = "user"
	RoleAdmin = "admin"
)

// Profile は、利用者の profiles の行。ニックネームは個人情報なので、ログに渡さない。
type Profile struct {
	ID   uuid.UUID
	Role string
	// Nickname は、未設定なら nil。
	Nickname *string
	// O2LastUsedAt は、最後に O2 を送った時刻。送ったことがなければ nil（タンクは満タン）。
	O2LastUsedAt *time.Time
	// GuidelinesAgreedAt は、ガイドラインに同意した時刻。未同意なら nil。
	GuidelinesAgreedAt *time.Time
	// SuspendedAt は、投稿停止にした時刻（F2、第2段階）。通常は nil。
	SuspendedAt *time.Time
}

// Agreed は、ガイドラインに同意しているかを返す。
func (p Profile) Agreed() bool { return p.GuidelinesAgreedAt != nil }

// fromRow は、sqlc が返した profiles の行を Profile にする。
func fromRow(row sqlcgen.Profile) Profile {
	p := Profile{
		ID:                 uuid.UUID(row.ID.Bytes),
		Role:               row.Role,
		O2LastUsedAt:       timePtr(row.O2LastUsedAt),
		GuidelinesAgreedAt: timePtr(row.GuidelinesAgreedAt),
		SuspendedAt:        timePtr(row.SuspendedAt),
	}
	if row.Nickname.Valid {
		p.Nickname = &row.Nickname.String
	}
	return p
}

func timePtr(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	return &t.Time
}
