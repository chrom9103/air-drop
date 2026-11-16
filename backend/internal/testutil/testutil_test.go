package testutil_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/chrom9103/air-drop/backend/internal/database/sqlcgen"
	"github.com/chrom9103/air-drop/backend/internal/testutil"
)

// 基盤が動くことを、profiles の取得で確かめる。
func TestCreateUser_GetProfile(t *testing.T) {
	tx := testutil.NewTx(t)
	id := testutil.CreateUser(t, tx)

	profile, err := sqlcgen.New(tx).GetProfile(context.Background(), id)
	if err != nil {
		t.Fatalf("GetProfile() error = %v", err)
	}
	if profile.ID != id {
		t.Errorf("profile.ID = %v, want %v", profile.ID, id)
	}
	if profile.Role != "user" {
		t.Errorf("profile.Role = %q, want %q", profile.Role, "user")
	}
	if profile.Nickname.Valid {
		t.Error("profile.Nickname is set, want null")
	}
}

// CreateAuthUser は profiles の行を作らない（BE-04 の自動作成のテストで使う）。
func TestCreateAuthUser_NoProfile(t *testing.T) {
	tx := testutil.NewTx(t)
	id := testutil.CreateAuthUser(t, tx)

	_, err := sqlcgen.New(tx).GetProfile(context.Background(), id)
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("GetProfile() error = %v, want %v", err, pgx.ErrNoRows)
	}
}

// サブテストのトランザクションで作った利用者が、ロールバック後に残らないことを確かめる。
func TestNewTx_RollsBack(t *testing.T) {
	var id pgtype.UUID
	t.Run("create", func(t *testing.T) {
		tx := testutil.NewTx(t)
		id = testutil.CreateUser(t, tx)
	})

	tx := testutil.NewTx(t)
	var exists bool
	err := tx.QueryRow(context.Background(),
		`select exists (select 1 from auth.users where id = $1)`, id).Scan(&exists)
	if err != nil {
		t.Fatalf("query auth.users: %v", err)
	}
	if exists {
		t.Error("auth.users の行がロールバック後も残っている")
	}
}
