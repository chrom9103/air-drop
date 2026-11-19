package auth

import (
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/chrom9103/air-drop/backend/internal/problem"
	"github.com/chrom9103/air-drop/backend/internal/profile"
)

// TestProfileError は、利用者がいない（profile.ErrNotFound。包まれていても）なら 401 unauthorized、
// それ以外は 500 internal_error にし、DB のエラーの文言を返さないことを確かめる。
func TestProfileError(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   problem.Code
	}{
		{"利用者がいない", profile.ErrNotFound, http.StatusUnauthorized, problem.Unauthorized},
		{"包まれた ErrNotFound", fmt.Errorf("ensure: %w", profile.ErrNotFound), http.StatusUnauthorized, problem.Unauthorized},
		{"DB のエラー", errors.New("connection refused"), http.StatusInternalServerError, problem.InternalError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ProfileError(tt.err)
			if got.GetStatus() != tt.wantStatus {
				t.Errorf("status = %d, want %d", got.GetStatus(), tt.wantStatus)
			}
			var apiErr *problem.ApiError
			if !errors.As(got, &apiErr) || apiErr.Code != tt.wantCode {
				t.Errorf("error = %#v, want code %q", got, tt.wantCode)
			}
			if got.Error() == tt.err.Error() {
				t.Errorf("detail %q leaks the original error", got.Error())
			}
		})
	}
}
