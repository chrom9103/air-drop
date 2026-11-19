package profile

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/chrom9103/air-drop/backend/internal/database"
	"github.com/chrom9103/air-drop/backend/internal/database/sqlcgen"
)

// ErrNotFound は、利用者がいない（auth.users にいない、または profiles の行が消えた）エラー。
// トークンは正しいが、利用者を削除した直後などに起きる。
var ErrNotFound = errors.New("profile not found")

// foreignKeyViolation は、外部キーの制約に違反したときの PostgreSQL のエラーコード。
const foreignKeyViolation = "23503"

// Store は、DB の profiles を読み書きする。どの呼び出しにも期限（database.WithQueryTimeout）を付ける。
type Store struct {
	db sqlcgen.DBTX
}

// NewStore は、db（本番は接続プール、テストはトランザクション）を使う Store を返す。
// OpenAPI の生成では DB を使わないので、nil でもよい。
func NewStore(db sqlcgen.DBTX) *Store {
	return &Store{db: db}
}

// EnsureProfile は、利用者の行がなければ作り、その行を返す。利用者がいなければ ErrNotFound を返す。
// 認証のたびに呼ばれ、ほとんどの場合は行がすでにあるので、まず読むだけの問い合わせ（GetProfile）で読み、
// 行がないとき（初めてのリクエスト）だけ、行を作る問い合わせ（EnsureProfile）を使う。
func (s *Store) EnsureProfile(ctx context.Context, userID uuid.UUID) (Profile, error) {
	ctx, cancel := database.WithQueryTimeout(ctx)
	defer cancel()
	q := sqlcgen.New(s.db)
	id := dbID(userID)

	p, err := one(q.GetProfile(ctx, id))
	if !errors.Is(err, ErrNotFound) {
		return p, err
	}

	row, err := q.EnsureProfile(ctx, id)
	switch {
	case err == nil:
		// EnsureProfileRow は profiles の全列を返すので、sqlcgen.Profile と同じ形（列を足して食い違えばコンパイルで気づく）
		return fromRow(sqlcgen.Profile(row)), nil
	case isForeignKeyViolation(err):
		// auth.users にいない（削除した直後など）
		return Profile{}, ErrNotFound
	case errors.Is(err, pgx.ErrNoRows):
		// 同じ利用者の初めてのリクエストが同時に来て、相手が先に行を作った（queries/profiles.sql）。下で読み直す
	default:
		return Profile{}, err
	}

	// 新しい文で読み直せば、相手の行が見える。読み直す前に行が消えていれば（利用者の削除のカスケード）ErrNotFound
	return one(q.GetProfile(ctx, id))
}

// AgreeGuidelines は、ガイドラインに同意した時刻を入れ、その行を返す。すでに同意していれば、最初に同意した時刻のままにする。
// 行がなければ ErrNotFound を返す。
func (s *Store) AgreeGuidelines(ctx context.Context, userID uuid.UUID) (Profile, error) {
	ctx, cancel := database.WithQueryTimeout(ctx)
	defer cancel()
	return one(sqlcgen.New(s.db).AgreeGuidelines(ctx, dbID(userID)))
}

// UpdateNickname は、ニックネームを nickname（検査済みのもの）に変え、その行を返す。行がなければ ErrNotFound を返す。
func (s *Store) UpdateNickname(ctx context.Context, userID uuid.UUID, nickname string) (Profile, error) {
	ctx, cancel := database.WithQueryTimeout(ctx)
	defer cancel()
	return one(sqlcgen.New(s.db).UpdateNickname(ctx, sqlcgen.UpdateNicknameParams{
		ID:       dbID(userID),
		Nickname: pgtype.Text{String: nickname, Valid: true},
	}))
}

// one は、1行を返すクエリの結果を Profile にする。行がなければ ErrNotFound にする。
func one(row sqlcgen.Profile, err error) (Profile, error) {
	switch {
	case err == nil:
		return fromRow(row), nil
	case errors.Is(err, pgx.ErrNoRows):
		return Profile{}, ErrNotFound
	default:
		return Profile{}, err
	}
}

func dbID(id uuid.UUID) pgtype.UUID {
	return pgtype.UUID{Bytes: id, Valid: true}
}

func isForeignKeyViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == foreignKeyViolation
}
