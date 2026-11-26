// Package authadmin は、サービス権限のキーで Supabase Auth の管理 API を呼ぶ。
//
// アカウント削除（DELETE /v1/me、API-10）で、利用者（auth.users の行）を消すのに使う。
// auth.users の行を消すと、連鎖削除でその人のデータが消える（docs/api/v1/me.md）。
//
// 管理 API の URL は利用者 ID を含み、キーはサービス権限を持つ秘密情報なので、このパッケージのエラーには、
// 処理名と HTTP ステータスだけを含め、URL・利用者 ID・キー・応答本文は含めない（docs/logging-and-errors.md）。
package authadmin

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
)

const (
	defaultHTTPTimeout = 10 * time.Second
	// maxResponseBytes は、応答本文を読み捨てる上限。
	maxResponseBytes = 1 << 20
)

// ErrUserNotFound は、消そうとした利用者がいない（Auth が 404 を返した）ことを表す。
// すでに消えているときにどう扱うかは、呼ぶ側が決める。
var ErrUserNotFound = errors.New("authadmin: user not found")

// Config は、Client の設定。
type Config struct {
	// SupabaseURL は、Supabase のプロジェクトの URL（末尾の / なし）。
	SupabaseURL string
	// ServiceRoleKey は、Supabase のサービス権限のキー（新しい形式の secret key、sb_secret_…）。
	ServiceRoleKey string
	// HTTPClient は、Auth を呼ぶ HTTP クライアント。nil なら、タイムアウト 10 秒のものを使う。
	HTTPClient *http.Client
}

// Client は、Supabase Auth の管理 API を呼ぶ。並行に使ってよい。
type Client struct {
	baseURL string // <SupabaseURL>/auth/v1
	key     string
	http    *http.Client
}

// New は、Client を作る。
func New(cfg Config) *Client {
	hc := cfg.HTTPClient
	if hc == nil {
		hc = &http.Client{Timeout: defaultHTTPTimeout}
	}
	return &Client{
		baseURL: strings.TrimRight(cfg.SupabaseURL, "/") + "/auth/v1",
		key:     cfg.ServiceRoleKey,
		http:    hc,
	}
}

// DeleteUser は、利用者 id を Supabase Auth から消す（論理削除ではなく、auth.users の行を消す）。
// 利用者がいなければ ErrUserNotFound を返す。
func (c *Client) DeleteUser(ctx context.Context, id uuid.UUID) error {
	const op = "delete user"
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, c.baseURL+"/admin/users/"+id.String(), nil)
	if err != nil {
		// url.Parse のエラーは URL（利用者 ID）を含むので、包まない。
		return fmt.Errorf("authadmin: %s failed: invalid request", op)
	}
	// Storage（internal/storage）と同じく、新しい形式の secret key は apikey ヘッダーで送る。
	// Authorization には JWT を入れるものなので、キーを入れない。
	// Auth の管理 API が apikey だけで通るかは、開発用 Supabase では未確認（推定）。
	req.Header.Set("apikey", c.key)
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("authadmin: %s failed: %w", op, stripURL(err))
	}
	defer func() { _ = resp.Body.Close() }()
	// 応答本文は使わない。接続を使い回せるよう、上限まで読み捨てる。
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxResponseBytes))
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return ErrUserNotFound
	case resp.StatusCode < 200 || resp.StatusCode > 299:
		// 応答本文は利用者の情報を含むことがあるので、ステータスだけを出す。
		return &StatusError{Op: op, Status: resp.StatusCode}
	}
	return nil
}

// StatusError は、Auth が 2xx・404 以外を返したことを表す。
type StatusError struct {
	Op     string
	Status int
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("authadmin: %s failed (status %d)", e.Op, e.Status)
}

// stripURL は、*url.Error から URL（利用者 ID を含む）を取り除き、内側のエラーだけを返す。
// context の取消しやタイムアウトは errors.Is で判定できるまま残る。internal/storage の stripURL と同じ。
func stripURL(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err
	}
	return err
}
