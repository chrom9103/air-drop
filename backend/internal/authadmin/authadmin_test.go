package authadmin

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// testKey は、テストで使うサービス権限のキー。エラーに出ないことを確かめる。
const testKey = "sb_secret_authadmin-unit-test-key"

// secretBody は、偽の Supabase が応答本文に入れる文字列。エラーに出ないことを確かめる。
const secretBody = "private-user-email@example.com"

// request は、偽の Supabase が受けたリクエスト。
type request struct {
	method, path, apikey, authorization string
	body                                []byte
}

// newFake は、status と本文 secretBody を返す偽の Supabase と、それに向けた Client を作る。
// 受けたリクエストは got に入る。
func newFake(t *testing.T, status int) (*Client, *request, *httptest.Server) {
	t.Helper()
	got := &request{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		*got = request{
			method:        r.Method,
			path:          r.URL.Path,
			apikey:        r.Header.Get("apikey"),
			authorization: r.Header.Get("Authorization"),
			body:          body,
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, `{"msg":"`+secretBody+`"}`)
	}))
	t.Cleanup(srv.Close)
	return New(Config{SupabaseURL: srv.URL, ServiceRoleKey: testKey}), got, srv
}

// assertNoSecrets は、エラーの文字列に、URL・キー・利用者 ID・応答本文が出ないことを確かめる。
func assertNoSecrets(t *testing.T, err error, srvURL string, id uuid.UUID) {
	t.Helper()
	for _, secret := range []string{srvURL, "/admin/users", testKey, id.String(), secretBody} {
		if strings.Contains(err.Error(), secret) {
			t.Errorf("error %q leaks %q", err.Error(), secret)
		}
	}
}

// TestDeleteUser は、管理 API の DELETE /auth/v1/admin/users/{id} を、サービス権限のキーを付けて本文なしで呼ぶことを確かめる。
// 受け入れテストの偽の Supabase（acceptance/fakesupabase_test.go）が受ける形と同じ。
func TestDeleteUser(t *testing.T) {
	for _, suffix := range []string{"", "/"} {
		t.Run("SupabaseURL"+suffix, func(t *testing.T) {
			_, got, srv := newFake(t, http.StatusOK)
			c := New(Config{SupabaseURL: srv.URL + suffix, ServiceRoleKey: testKey})
			id := uuid.New()

			if err := c.DeleteUser(context.Background(), id); err != nil {
				t.Fatalf("DeleteUser error = %v", err)
			}
			if got.method != http.MethodDelete {
				t.Errorf("method = %q, want DELETE", got.method)
			}
			if want := "/auth/v1/admin/users/" + id.String(); got.path != want {
				t.Errorf("path = %q, want %q", got.path, want)
			}
			if got.apikey != testKey {
				t.Errorf("apikey header is not the service role key")
			}
			if got.authorization != "" {
				t.Errorf("Authorization header is set, want none")
			}
			if len(got.body) != 0 {
				t.Errorf("body = %q, want empty", got.body)
			}
		})
	}
}

// TestDeleteUser_NotFound は、利用者がいない（404）なら ErrUserNotFound を返すことを確かめる。
func TestDeleteUser_NotFound(t *testing.T) {
	c, _, srv := newFake(t, http.StatusNotFound)
	id := uuid.New()

	err := c.DeleteUser(context.Background(), id)

	if !errors.Is(err, ErrUserNotFound) {
		t.Fatalf("error = %v, want ErrUserNotFound", err)
	}
	assertNoSecrets(t, err, srv.URL, id)
}

// TestDeleteUser_StatusError は、2xx・404 以外なら、ステータスを持つ StatusError を返し、
// エラーに URL・キー・利用者 ID・応答本文が出ないことを確かめる。
func TestDeleteUser_StatusError(t *testing.T) {
	for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusInternalServerError} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			c, _, srv := newFake(t, status)
			id := uuid.New()

			err := c.DeleteUser(context.Background(), id)

			var se *StatusError
			if !errors.As(err, &se) {
				t.Fatalf("error = %v, want *StatusError", err)
			}
			if se.Status != status {
				t.Errorf("Status = %d, want %d", se.Status, status)
			}
			if errors.Is(err, ErrUserNotFound) {
				t.Error("error is ErrUserNotFound, want not")
			}
			assertNoSecrets(t, err, srv.URL, id)
		})
	}
}

// TestDeleteUser_NetworkError は、Supabase に届かないとき、エラーに URL・利用者 ID が出ないことを確かめる。
func TestDeleteUser_NetworkError(t *testing.T) {
	c, _, srv := newFake(t, http.StatusOK)
	srv.Close()
	id := uuid.New()

	err := c.DeleteUser(context.Background(), id)

	if err == nil {
		t.Fatal("DeleteUser error = nil, want an error")
	}
	assertNoSecrets(t, err, srv.URL, id)
}

// TestDeleteUser_ContextCanceled は、取り消した context で呼ぶと、context.Canceled と判定できるエラーを返すことを確かめる。
// 呼ぶ側（problem）が、クライアントの切断を 5xx として記録しないために使う。
func TestDeleteUser_ContextCanceled(t *testing.T) {
	c, _, srv := newFake(t, http.StatusOK)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	id := uuid.New()

	err := c.DeleteUser(ctx, id)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("errors.Is(err, context.Canceled) = false, err = %v", err)
	}
	assertNoSecrets(t, err, srv.URL, id)
}
