package drop

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/danielgtaylor/huma/v2/humatest"

	"github.com/chrom9103/air-drop/backend/internal/location"
)

// TestPositionQuery は、一覧のクエリの位置を、3つとも渡したときだけ使い、何も渡さなければ nil にすることを確かめる。
// 一部だけのとき（400）は、drop_test.go の TestInputValidation がリクエストを通して確かめる。
func TestPositionQuery(t *testing.T) {
	tests := []struct {
		name    string
		query   string
		want    *location.Position
		wantErr int
	}{
		{"渡さない", "", nil, 0},
		{"3つとも", "lat=35.5667&lng=139.4025&accuracy_m=10", &location.Position{Lat: 35.5667, Lng: 139.4025, AccuracyM: 10}, 0},
		// 値が 0 でも、渡したことになる
		{"3つとも（誤差が 0）", "lat=35.5667&lng=139.4025&accuracy_m=0", &location.Position{Lat: 35.5667, Lng: 139.4025}, 0},
		{"誤差がない", "lat=35.5667&lng=139.4025", nil, 1},
		{"緯度だけ", "lat=35.5667", nil, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/v1/me/catches?"+tt.query, nil)
			ctx := humatest.NewContext(nil, req, httptest.NewRecorder())
			// Huma がクエリを読んで入れる値の代わりに、want の値（なければ 0）を渡す
			var lat, lng, acc float64
			if tt.want != nil {
				lat, lng, acc = tt.want.Lat, tt.want.Lng, tt.want.AccuracyM
			}

			got, errs := positionQuery(ctx, lat, lng, acc)

			if len(errs) != tt.wantErr {
				t.Fatalf("errors = %d, want %d", len(errs), tt.wantErr)
			}
			switch {
			case tt.want == nil && got != nil:
				t.Errorf("position = %+v, want nil", *got)
			case tt.want != nil && (got == nil || *got != *tt.want):
				t.Errorf("position = %v, want %+v", got, *tt.want)
			}
		})
	}
}
