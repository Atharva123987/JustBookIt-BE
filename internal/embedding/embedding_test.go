package embedding

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestEmbedSendsModelAndParsesVector(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		var in map[string]string
		_ = json.NewDecoder(r.Body).Decode(&in)
		if in["model"] != "m" || in["input"] != "query: dreams" || r.Header.Get("Authorization") != "Bearer k" {
			t.Errorf("bad request: %v %s", in, r.Header.Get("Authorization"))
		}
		_, _ = w.Write([]byte(`{"data":[{"embedding":[0.1,0.2]}]}`))
	}))
	defer srv.Close()
	v, err := NewClient(srv.URL, "k", "m").EmbedQuery(context.Background(), "dreams")
	if err != nil || len(v) != 2 || calls != 2 {
		t.Fatalf("v=%v err=%v calls=%d", v, err, calls)
	}
}

func TestEmbedNotConfigured(t *testing.T) {
	if _, err := NewClient("http://x", "", "m").EmbedQuery(context.Background(), "t"); err != ErrNotConfigured {
		t.Fatalf("err = %v, want ErrNotConfigured", err)
	}
}
