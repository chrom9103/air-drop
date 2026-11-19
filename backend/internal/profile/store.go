package profile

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

// ErrNotFound は、利用者がいない（auth.users にいない、または profiles の行が消えた）エラー。
// トークンは正しいが、利用者を削除した直後などに起きる。
var ErrNotFound = errors.New("profile not found")

// QueryTimeout は、Store が1回の呼び出しで DB を待つ上限。
// DB や pooler が応答しないときに、リクエストとプールの接続が止まったままにならないようにする。
const QueryTimeout = 5 * time.Second

// foreignKeyViolation は、外部キーの制約に違反したときの PostgreSQL のエラーコード。
const foreignKeyViolation = "23503"

// Store は、DB の profiles を読み書きする。どの呼び出しにも QueryTimeout の期限を付ける。
type Store struct {
	q *sqlcgen.Queries
}

// NewStore は、db（本番は接続プール、テストはトランザクション）を使う Store を返す。
func NewStore(db sqlcgen.DBTX) *Store {
	return &Store{q: sqlcgen.New(db)}
}

// EnsureProfile は、利用者の行がなければ作り、その行を返す。利用者がいなければ ErrNotFound を返す。
// 認証のたびに呼ばれ、ほとんどの場合は行がすでにあるので、まず読むだけにする。
// 行がないとき（初めてのリクエスト）だけ、作ってから読み直す。同じ利用者の初めてのリクエストが同時に来ても、
// 作る文は on conflict do nothing で、読み直す文は相手が作った行も見えるので、どちらも同じ行を返す。
func (s *Store) EnsureProfile(ctx context.Context, userID uuid.UUID) (Profile, error) {
	ctx, cancel := context.WithTimeout(ctx, QueryTimeout)
	defer cancel()
	id := pgtype.UUID{Bytes: userID, Valid: true}

	p, err := one(s.q.GetProfile(ctx, id))
	if !errors.Is(err, ErrNotFound) {
		return p, err
	}
	if err := s.q.EnsureProfile(ctx, id); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == foreignKeyViolation {
			// auth.users にいない（削除した直後など）
			return Profile{}, ErrNotFound
		}
		return Profile{}, err
	}
	// 作ってから読み直すまでに消えていれば（利用者の削除のカスケード）ErrNotFound
	return one(s.q.GetProfile(ctx, id))
}

// AgreeGuidelines は、ガイドラインに同意した時刻を入れ、その行を返す。すでに同意していれば、最初に同意した時刻のままにする。
// 行がなければ ErrNotFound を返す。
func (s *Store) AgreeGuidelines(ctx context.Context, userID uuid.UUID) (Profile, error) {
	ctx, cancel := context.WithTimeout(ctx, QueryTimeout)
	defer cancel()
	return one(s.q.AgreeGuidelines(ctx, pgtype.UUID{Bytes: userID, Valid: true}))
}

// UpdateNickname は、ニックネームを nickname（検査済みのもの）に変え、その行を返す。行がなければ ErrNotFound を返す。
func (s *Store) UpdateNickname(ctx context.Context, userID uuid.UUID, nickname string) (Profile, error) {
	ctx, cancel := context.WithTimeout(ctx, QueryTimeout)
	defer cancel()
	return one(s.q.UpdateNickname(ctx, sqlcgen.UpdateNicknameParams{
		ID:       pgtype.UUID{Bytes: userID, Valid: true},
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
