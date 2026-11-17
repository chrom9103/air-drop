package auth

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/chrom9103/air-drop/backend/internal/database/sqlcgen"
)

// ErrUnknownUser は、トークンは正しいが auth.users にいない利用者（削除した直後など）のエラー。
var ErrUnknownUser = errors.New("unknown user")

// foreignKeyViolation は、外部キーの制約に違反したときの PostgreSQL のエラーコード。
const foreignKeyViolation = "23503"

// ProfileEnsurer は、認証に成功した利用者の profiles の行を用意する。
type ProfileEnsurer interface {
	EnsureProfile(ctx context.Context, userID uuid.UUID) error
}

// ProfileEnsurerFunc は、関数を ProfileEnsurer として使うための型。テストで偽物を作るのに使う。
type ProfileEnsurerFunc func(ctx context.Context, userID uuid.UUID) error

// EnsureProfile は f を呼ぶ。
func (f ProfileEnsurerFunc) EnsureProfile(ctx context.Context, userID uuid.UUID) error {
	return f(ctx, userID)
}

// DBProfileEnsurer は、DB の profiles に行を作る。
type DBProfileEnsurer struct {
	db sqlcgen.DBTX
}

// NewProfileEnsurer は、db（本番は接続プール、テストはトランザクション）を使う ProfileEnsurer を返す。
func NewProfileEnsurer(db sqlcgen.DBTX) *DBProfileEnsurer {
	return &DBProfileEnsurer{db: db}
}

// EnsureProfile は、行がなければ作る。auth.users にいない利用者なら ErrUnknownUser を返す。
func (e *DBProfileEnsurer) EnsureProfile(ctx context.Context, userID uuid.UUID) error {
	err := sqlcgen.New(e.db).EnsureProfile(ctx, pgtype.UUID{Bytes: userID, Valid: true})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == foreignKeyViolation {
		return ErrUnknownUser
	}
	return err
}
