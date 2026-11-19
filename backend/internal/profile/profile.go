// Package profile は、利用者の profiles の行（型、O2 のタンクなどの規則）と、DB への読み書きを持つ（docs/db.md）。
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

// TankRefill は、O2 のタンクが空から満タンになるまでの時間（docs/db.md の profiles）。
// O2 を送るときの満タンかの確認（API-05 の SQL）にも、この値を渡して使う。
const TankRefill = time.Hour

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

// TankFullAt は、now の時点でタンクが満タンでなければ、満タンになる時刻と true を返す。
// 満タン（送ったことがない、または TankRefill 以上たった）なら false を返す。
func (p Profile) TankFullAt(now time.Time) (time.Time, bool) {
	if p.O2LastUsedAt == nil {
		return time.Time{}, false
	}
	fullAt := p.O2LastUsedAt.Add(TankRefill)
	if !fullAt.After(now) {
		return time.Time{}, false
	}
	return fullAt, true
}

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
