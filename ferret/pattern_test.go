package ferret

import "testing"

func TestCanonicalPattern(t *testing.T) {
	tests := []struct {
		name string
		path string
		want string
	}{
		{"single wildcard", "/u/{id}", "/u/{p0}"},
		{"multiple wildcards", "/u/{id}/x/{y}", "/u/{p0}/x/{p1}"},
		{"multi wildcard", "/u/{id...}", "/u/{p0...}"},
		{"exact trailing slash", "/u/{$}", "/u/{$}"},
		{"no wildcard", "/plain", "/plain"},
		{"root", "/", "/"},
		{"prefixed", "/api/u/{id}", "/api/u/{p0}"},
		{"trailing slash", "/u/{id}/", "/u/{p0}/"},
		{"mixed multi", "/u/{id}/{rest...}", "/u/{p0}/{p1...}"},
		{"unclosed wildcard", "/u/{id", "/u/{id"},
		{"empty wildcard", "/u/{}", "/u/{}"},
		{"invalid name", "/u/{1id}", "/u/{1id}"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := canonicalPattern(tc.path); got != tc.want {
				t.Fatalf("canonicalPattern(%q) = %q, want %q", tc.path, got, tc.want)
			}
		})
	}
}
