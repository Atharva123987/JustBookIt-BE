package service

import (
	"testing"

	"ticketBookingSystem/models"
)

func TestKeepChunkSource(t *testing.T) {
	cases := map[string]bool{"": true, "movie": true, "faq": false, "theatre": false}
	for src, want := range cases {
		if got := keepChunkSource(src); got != want {
			t.Errorf("keepChunkSource(%q)=%v want %v", src, got, want)
		}
	}
}

func TestApplyScoreMargin(t *testing.T) {
	chunks := []models.KnowledgeChunk{
		{SourceID: "a", Score: 0.646}, {SourceID: "b", Score: 0.618},
		{SourceID: "c", Score: 0.589}, {SourceID: "d", Score: 0.583}, {SourceID: "e", Score: 0.582},
	}
	got := applyScoreMargin(chunks, 0.58, 0.03)
	if len(got) != 2 || got[0].SourceID != "a" || got[1].SourceID != "b" {
		t.Fatalf("unexpected result %+v", got)
	}
	// min score dominates when top score is low
	low := []models.KnowledgeChunk{{SourceID: "x", Score: 0.60}, {SourceID: "y", Score: 0.59}}
	if got := applyScoreMargin(low, 0.595, 0.03); len(got) != 1 {
		t.Fatalf("expected 1, got %+v", got)
	}
	if got := applyScoreMargin(nil, 0.58, 0.03); len(got) != 0 {
		t.Fatalf("expected empty")
	}
}
