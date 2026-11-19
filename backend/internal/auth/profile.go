package auth

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/chrom9103/air-drop/backend/internal/database/sqlcgen"
)

// ErrUnknownUser は、トークンは正しいが auth.users にいない利用者（削除した直後など）のエラー。
var ErrUnknownUser = errors.New("unknown user")

// foreignKeyViolation は、外部キーの制約に違反したときの PostgreSQL のエラーコード。
const foreignKeyViolation = "23503"

// 利用者の権限（profiles.role）。
const (
	RoleUser  = "user"
	RoleAdmin = "admin"
)

// Profile は、利用者の profiles の行。認可の確認と GET /v1/me に使う。
// ニックネームは個人情報なので、ログに渡さない。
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

// ProfileFromRow は、sqlc が返した profiles の行を Profile にする。
func ProfileFromRow(row sqlcgen.Profile) Profile {
	return newProfile(row.ID, row.Role, row.Nickname, row.O2LastUsedAt, row.GuidelinesAgreedAt, row.SuspendedAt)
}

func newProfile(id pgtype.UUID, role string, nickname pgtype.Text, o2LastUsedAt, agreedAt, suspendedAt pgtype.Timestamptz) Profile {
	p := Profile{
		ID:                 uuid.UUID(id.Bytes),
		Role:               role,
		O2LastUsedAt:       timePtr(o2LastUsedAt),
		GuidelinesAgreedAt: timePtr(agreedAt),
		SuspendedAt:        timePtr(suspendedAt),
	}
	if nickname.Valid {
		p.Nickname = &nickname.String
	}
	return p
}

func timePtr(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	return &t.Time
}

// ProfileEnsurer は、認証に成功した利用者の profiles の行を用意し（なければ作り）、その行を返す。
type ProfileEnsurer interface {
	EnsureProfile(ctx context.Context, userID uuid.UUID) (Profile, error)
}

// ProfileEnsurerFunc は、関数を ProfileEnsurer として使うための型。テストで偽物を作るのに使う。
type ProfileEnsurerFunc func(ctx context.Context, userID uuid.UUID) (Profile, error)

// EnsureProfile は f を呼ぶ。
func (f ProfileEnsurerFunc) EnsureProfile(ctx context.Context, userID uuid.UUID) (Profile, error) {
	return f(ctx, userID)
}

// DBProfileEnsurer は、DB の profiles に行を作り、読む。
type DBProfileEnsurer struct {
	db sqlcgen.DBTX
}

// NewProfileEnsurer は、db（本番は接続プール、テストはトランザクション）を使う ProfileEnsurer を返す。
func NewProfileEnsurer(db sqlcgen.DBTX) *DBProfileEnsurer {
	return &DBProfileEnsurer{db: db}
}

// EnsureProfile は、行がなければ作り、その行を返す。auth.users にいない利用者なら ErrUnknownUser を返す。
func (e *DBProfileEnsurer) EnsureProfile(ctx context.Context, userID uuid.UUID) (Profile, error) {
	q := sqlcgen.New(e.db)
	id := pgtype.UUID{Bytes: userID, Valid: true}

	row, err := q.EnsureProfile(ctx, id)
	if err == nil {
		return newProfile(row.ID, row.Role, row.Nickname, row.O2LastUsedAt, row.GuidelinesAgreedAt, row.SuspendedAt), nil
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == foreignKeyViolation {
		return Profile{}, ErrUnknownUser
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return Profile{}, err
	}

	// 同じ利用者の初めてのリクエストが同時に来て、相手が先に行を作った（queries/profiles.sql）。
	// 新しい文で読み直せば、相手の行が見える。
	got, err := q.GetProfile(ctx, id)
	if err != nil {
		return Profile{}, err
	}
	return ProfileFromRow(got), nil
}
