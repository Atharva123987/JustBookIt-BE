package service

import (
	"testing"

	"ticketBookingSystem/models"

	"go.mongodb.org/mongo-driver/bson/primitive"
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

func mk(n byte) models.Movie {
	var id primitive.ObjectID
	id[11] = n
	return models.Movie{ID: id}
}

func ids(ms []models.Movie) []byte {
	out := []byte{}
	for _, m := range ms {
		out = append(out, m.ID[11])
	}
	return out
}

func TestMergeSearchResultsPaging(t *testing.T) {
	vector := []models.Movie{mk(9), mk(3)}
	text := []models.Movie{mk(1), mk(2), mk(3), mk(4), mk(5)}

	p1, c1 := mergeSearchResults(vector, text, 3, true)
	if g := ids(p1); string(g) != string([]byte{9, 3, 1}) {
		t.Fatalf("page1 %v", g)
	}
	if c1 != mk(1).ID.Hex() {
		t.Fatalf("cursor1 %s", c1)
	}

	// next page: text after cursor, vector matches excluded, capped at limit
	text2 := []models.Movie{mk(2), mk(3), mk(4), mk(5), mk(6)}
	p2, c2 := mergeSearchResults(vector, text2, 3, false)
	if g := ids(p2); string(g) != string([]byte{2, 4, 5}) {
		t.Fatalf("page2 %v", g)
	}
	if c2 != mk(5).ID.Hex() {
		t.Fatalf("cursor2 %s", c2)
	}
}

func TestMergeSearchResultsVectorFillsPage(t *testing.T) {
	vector := []models.Movie{mk(7), mk(8)}
	text := []models.Movie{mk(1), mk(2)}
	p, c := mergeSearchResults(vector, text, 2, true)
	if len(p) != 2 || c != zeroCursor {
		t.Fatalf("got %v cursor %s", ids(p), c)
	}
}

func TestMergeSearchResultsNoVector(t *testing.T) {
	// Everything fits, so this is the last page.
	p, c := mergeSearchResults(nil, []models.Movie{mk(1), mk(2)}, 5, true)
	if len(p) != 2 || c != "" {
		t.Fatalf("got %v %s", ids(p), c)
	}
	p, c = mergeSearchResults(nil, []models.Movie{mk(1), mk(2)}, 2, true)
	if len(p) != 2 || c != "" {
		t.Fatalf("exactly full last page: got %v %q", ids(p), c)
	}
	p, c = mergeSearchResults(nil, []models.Movie{mk(1), mk(2), mk(3)}, 2, true)
	if len(p) != 2 || c != mk(2).ID.Hex() {
		t.Fatalf("more pages: got %v %q", ids(p), c)
	}
	p, c = mergeSearchResults(nil, nil, 5, true)
	if len(p) != 0 || c != "" {
		t.Fatalf("empty case: %v %q", ids(p), c)
	}
}
