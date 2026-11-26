// Package storage は、Supabase Storage の非公開バケット `drops` を扱う。
//
// 画像・音声は Go を経由させず、ここで発行する署名付き URL でブラウザが Storage と直接やり取りする
// （docs/backend.md §2-4、docs/db.md の Storage）。
//
// 署名付き URL は、知っていればファイルを読み書きできる秘密情報で、パスは利用者 ID を含む。
// そのため、このパッケージのエラーには、処理名と HTTP ステータスだけを含め、
// URL・パス・キー・Storage の応答本文は含めない（docs/logging-and-errors.md）。
package storage

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Bucket は、画像・音声を置く非公開バケットの名前（DB-10）。
const Bucket = "drops"

const (
	defaultHTTPTimeout = 10 * time.Second
	// maxDeleteBatch は、1回の削除の要求に入れるパスの数の上限。
	// Supabase Storage の上限に合わせている（推定。超えたら分けて送る）。
	maxDeleteBatch = 1000
	// maxResponseBytes は、Storage の応答本文を読む上限。
	maxResponseBytes = 1 << 20
)

// Config は、Client の設定。
type Config struct {
	// SupabaseURL は、Supabase のプロジェクトの URL（末尾の / なし）。
	SupabaseURL string
	// ServiceRoleKey は、Supabase のサービス権限のキー（新しい形式の secret key、sb_secret_…）。
	ServiceRoleKey string
	// SignedURLTTL は、署名付き URL の有効期限。
	SignedURLTTL time.Duration
	// HTTPClient は、Storage を呼ぶ HTTP クライアント。nil なら、タイムアウト 10 秒のものを使う。
	HTTPClient *http.Client
	// Now は、今の時刻を返す。nil なら time.Now。テストで差し替える。
	Now func() time.Time
}

// Client は、Supabase Storage の REST API を呼ぶ。並行に使ってよい。
type Client struct {
	baseURL string // <SupabaseURL>/storage/v1
	key     string
	ttl     time.Duration
	http    *http.Client
	now     func() time.Time
}

// New は、Client を作る。
func New(cfg Config) *Client {
	hc := cfg.HTTPClient
	if hc == nil {
		hc = &http.Client{Timeout: defaultHTTPTimeout}
	}
	now := cfg.Now
	if now == nil {
		now = time.Now
	}
	return &Client{
		baseURL: strings.TrimRight(cfg.SupabaseURL, "/") + "/storage/v1",
		key:     cfg.ServiceRoleKey,
		ttl:     cfg.SignedURLTTL,
		http:    hc,
		now:     now,
	}
}

// SignedURL は、署名付き URL とその有効期限。
// URL は秘密情報なので、文字列にしたりログに渡したりしても、URL そのものは出ない。
type SignedURL struct {
	URL       string
	ExpiresAt time.Time
}

// String は、URL を伏せた文字列を返す（fmt で誤って出しても漏れないようにする）。
func (s SignedURL) String() string { return "[REDACTED]" }

// GoString は、%#v でも URL を伏せる。
func (s SignedURL) GoString() string { return "storage.SignedURL{[REDACTED]}" }

// LogValue は、slog に渡しても URL を出さないようにする。
func (s SignedURL) LogValue() slog.Value { return slog.StringValue("[REDACTED]") }

// SignUpload は、path にファイルを1つアップロードするための署名付き URL を発行する。
//
// ExpiresAt は設定の有効期限から計算する。Supabase のアップロード用の URL は、期限を指定できず
// Supabase 側で2時間に決まる（開発用 Supabase で確かめた。期限を指定する方法は見つかっていない）ため、
// 実際の期限より短い。
func (c *Client) SignUpload(ctx context.Context, path string) (SignedURL, error) {
	const op = "sign upload"
	expiresAt := c.now().Add(c.ttl)
	var res struct {
		URL string `json:"url"`
	}
	if err := c.do(ctx, op, http.MethodPost, "/object/upload/sign/"+Bucket+"/"+escapePath(path), struct{}{}, &res); err != nil {
		return SignedURL{}, err
	}
	u, err := c.absolute(op, res.URL)
	if err != nil {
		return SignedURL{}, err
	}
	return SignedURL{URL: u, ExpiresAt: expiresAt}, nil
}

// SignRead は、path のファイルを読むための署名付き URL を発行する。ファイルがなければエラーを返す。
func (c *Client) SignRead(ctx context.Context, path string) (SignedURL, error) {
	const op = "sign read"
	expiresAt := c.now().Add(c.ttl)
	req := struct {
		ExpiresIn int64 `json:"expiresIn"`
	}{ExpiresIn: c.ttlSeconds()}
	var res struct {
		SignedURL string `json:"signedURL"`
	}
	if err := c.do(ctx, op, http.MethodPost, "/object/sign/"+Bucket+"/"+escapePath(path), req, &res); err != nil {
		return SignedURL{}, err
	}
	u, err := c.absolute(op, res.SignedURL)
	if err != nil {
		return SignedURL{}, err
	}
	return SignedURL{URL: u, ExpiresAt: expiresAt}, nil
}

// SignReadMany は、paths のファイルを読むための署名付き URL を1回の要求でまとめて発行し、パスごとに返す。
// paths が空なら Storage を呼ばない。1つでも発行できなければ（ファイルがないなど）エラーを返す。
func (c *Client) SignReadMany(ctx context.Context, paths []string) (map[string]SignedURL, error) {
	const op = "sign read many"
	out := make(map[string]SignedURL, len(paths))
	if len(paths) == 0 {
		return out, nil
	}
	expiresAt := c.now().Add(c.ttl)
	req := struct {
		ExpiresIn int64    `json:"expiresIn"`
		Paths     []string `json:"paths"`
	}{ExpiresIn: c.ttlSeconds(), Paths: paths}
	var res []struct {
		Path      string          `json:"path"`
		SignedURL *string         `json:"signedURL"`
		Error     json.RawMessage `json:"error"`
	}
	if err := c.do(ctx, op, http.MethodPost, "/object/sign/"+Bucket, req, &res); err != nil {
		return nil, err
	}
	for _, r := range res {
		if hasError(r.Error) || r.SignedURL == nil {
			return nil, fmt.Errorf("storage: %s failed: some objects could not be signed", op)
		}
		u, err := c.absolute(op, *r.SignedURL)
		if err != nil {
			return nil, err
		}
		out[r.Path] = SignedURL{URL: u, ExpiresAt: expiresAt}
	}
	for _, p := range paths {
		if _, ok := out[p]; !ok {
			return nil, fmt.Errorf("storage: %s failed: some objects are missing in the response", op)
		}
	}
	return out, nil
}

// Delete は、paths のファイルを消す。paths が空なら Storage を呼ばない。
// もともとないファイルはエラーにしない（Supabase は消したものだけを返す）。
// 多いときは maxDeleteBatch 件ずつに分けて送り、失敗したらそこで止める（それまでの分は消えている）。
func (c *Client) Delete(ctx context.Context, paths []string) error {
	const op = "delete"
	for start := 0; start < len(paths); start += maxDeleteBatch {
		end := min(start+maxDeleteBatch, len(paths))
		req := struct {
			Prefixes []string `json:"prefixes"`
		}{Prefixes: paths[start:end]}
		if err := c.do(ctx, op, http.MethodDelete, "/object/"+Bucket, req, nil); err != nil {
			return err
		}
	}
	return nil
}

// do は、Storage の API を呼ぶ。out が nil でなければ、応答本文を JSON として読み込む。
func (c *Client) do(ctx context.Context, op, method, path string, body, out any) error {
	b, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("storage: %s failed: encode request: %w", op, err)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, bytes.NewReader(b))
	if err != nil {
		// url.Parse のエラーは URL（パス）を含むので、包まない。
		return fmt.Errorf("storage: %s failed: invalid request", op)
	}
	req.Header.Set("Content-Type", "application/json")
	// 新しい形式の secret key は apikey ヘッダーで送る（apikey だけで通ることを開発用 Supabase で確かめた）。
	// Authorization には JWT を入れるものなので、キーを入れない。
	req.Header.Set("apikey", c.key)

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("storage: %s failed: %w", op, stripURL(err))
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return fmt.Errorf("storage: %s failed: read response: %w", op, stripURL(err))
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		// 応答本文はパスを含むことがあるので、ステータスだけを出す。
		return &StatusError{Op: op, Status: resp.StatusCode}
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(data, out); err != nil {
		// json のエラーは本文の一部を含むことがあるので、包まない。
		return fmt.Errorf("storage: %s failed: unexpected response", op)
	}
	return nil
}

// StatusError は、Storage が 2xx 以外を返したことを表す。
type StatusError struct {
	Op     string
	Status int
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("storage: %s failed (status %d)", e.Op, e.Status)
}

// absolute は、Storage が返す相対の URL（/object/...）を絶対の URL にする。
func (c *Client) absolute(op, rel string) (string, error) {
	if !strings.HasPrefix(rel, "/object/") {
		return "", fmt.Errorf("storage: %s failed: unexpected signed URL", op)
	}
	return c.baseURL + rel, nil
}

// ttlSeconds は、有効期限を秒で返す（Storage の expiresIn は秒）。1秒未満は1秒にする。
func (c *Client) ttlSeconds() int64 {
	return max(int64(c.ttl/time.Second), 1)
}

// escapePath は、/ 区切りのパスの各要素をエスケープする。
func escapePath(p string) string {
	parts := strings.Split(p, "/")
	for i, s := range parts {
		parts[i] = url.PathEscape(s)
	}
	return strings.Join(parts, "/")
}

// hasError は、要素ごとの error が null でも空でもないかを返す。
func hasError(raw json.RawMessage) bool {
	s := strings.TrimSpace(string(raw))
	return s != "" && s != "null" && s != `""`
}

// stripURL は、*url.Error から URL（パスを含む）を取り除き、内側のエラーだけを返す。
// context の取消しやタイムアウトは errors.Is で判定できるまま残る。
func stripURL(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err
	}
	return err
}
