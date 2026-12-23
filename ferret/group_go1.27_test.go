//go:build go1.27

package ferret

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rambollwong/rainbowferret/handler"
)

func namedHandler(_ context.Context, _ struct{}) (int, string, error) {
	return 0, "named", nil
}

func TestGroupGetHandlerAcceptsHandlerFunc(t *testing.T) {
	sm := http.NewServeMux()
	g := NewRootGroup(sm)

	g.GetHandler("/named", namedHandler)
	g.GetHandler("/literal", func(_ context.Context, _ struct{}) (int, string, error) {
		return 0, "literal", nil
	})
	g.GetHandler("/typed", handler.HandlerFunc[struct{}, string](func(_ context.Context, _ struct{}) (int, string, error) {
		return 0, "typed", nil
	}))

	h := g.Handler()
	for _, tc := range []struct {
		path string
		want string
	}{
		{"/named", "named"},
		{"/literal", "literal"},
		{"/typed", "typed"},
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", tc.path, nil))
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), tc.want) {
			t.Fatalf("%s: code=%d body=%q", tc.path, w.Code, w.Body.String())
		}
	}
}
