// Package profile は、利用者の profiles の行の型と、DB への読み書きを持つ（docs/db.md）。
// 認証・認可（internal/auth）や各エンドポイントは、行の扱いをここに任せる。
package profile

import (
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/chrom9103/air-drop/backend/internal/database/sqlcgen"
)

// TankRefill は、O2 のタンクが空から満タンになるまでの時間（docs/db.md の profiles）。
const TankRefill = time.Hour

// Profile は、利用者の profiles の行。ニックネームは個人情報なので、ログに渡さない。
type Profile struct {
	ID uuid.UUID
	// Role は、user か admin。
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

// RoleAdmin は、管理者の Role。DB の check 制約（role in ('user', 'admin')）と同じ値。
const RoleAdmin = "admin"

// IsAdmin は、管理者（Role が admin）かを返す。
func (p Profile) IsAdmin() bool { return p.Role == RoleAdmin }

// TankFullAt は、now の時点でタンクが満タンでなければ、満タンになる時刻と true を返す。
// 満タン（送ったことがない、または最後に送ってから TankRefill 以上たった）なら false を返す。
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
