package controller

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

// GetMovieShows must reject a request that is missing either coordinate
// before it reaches the service.
func TestGetMovieShowsRequiresLatAndLng(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cases := map[string]map[string]string{
		"missing lat":  {"lng": "72.84"},
		"missing lng":  {"lat": "19.21"},
		"missing both": {},
	}
	for name, loc := range cases {
		t.Run(name, func(t *testing.T) {
			w := httptest.NewRecorder()
			ctx, _ := gin.CreateTestContext(w)
			ctx.Request = httptest.NewRequest(http.MethodGet, "/movie/m1/shows", nil)
			ctx.Params = gin.Params{{Key: "movieId", Value: "m1"}}
			for k, v := range loc {
				ctx.Set(k, v)
			}
			(&movieController{}).GetMovieShows(ctx)
			if w.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400 (body %s)", w.Code, w.Body.String())
			}
		})
	}
}
