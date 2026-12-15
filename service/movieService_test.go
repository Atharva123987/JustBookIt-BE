package service

import (
	"testing"
)

func TestKeepChunkSource(t *testing.T) {
	cases := map[string]bool{"": true, "movie": true, "faq": false, "theatre": false}
	for src, want := range cases {
		if got := keepChunkSource(src); got != want {
			t.Errorf("keepChunkSource(%q)=%v want %v", src, got, want)
		}
	}
}
