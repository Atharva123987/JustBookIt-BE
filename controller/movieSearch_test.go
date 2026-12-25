package controller

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"ticketBookingSystem/models"

	"github.com/gin-gonic/gin"
)

type fakeMovieService struct {
	searchCalled, listCalled bool
	gotEmbedding             []float32
	gotText                  string
}

func (f *fakeMovieService) GetAllMovies(ctx *gin.Context, limit int, lastId, searchText string) ([]models.Movie, error) {
	f.listCalled = true
	return nil, nil
}
func (f *fakeMovieService) SearchMovies(ctx *gin.Context, limit int, lastId, searchText string, embedding []float32) ([]models.Movie, string, error) {
	f.searchCalled, f.gotEmbedding, f.gotText = true, embedding, searchText
	return nil, "", nil
}
func (f *fakeMovieService) GetMovieDetails(ctx *gin.Context, movieId string) (*models.Movie, error) {
	return nil, nil
}
func (f *fakeMovieService) GetShowsByLocation(ctx *gin.Context, l *models.LocationMessage, movieId string, pageSize int, lastId string) ([]models.LocationWithShow, error) {
	return nil, nil
}
func (f *fakeMovieService) GetSeatingAvailability(ctx *gin.Context, showId string) (*models.Show, error) {
	return nil, nil
}

func runGetAllMovies(t *testing.T, url string, embed func(context.Context, string) ([]float32, error)) *fakeMovieService {
	t.Helper()
	gin.SetMode(gin.TestMode)
	old := embedQuery
	embedQuery = embed
	defer func() { embedQuery = old }()
	fs := &fakeMovieService{}
	w := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(w)
	ctx.Request = httptest.NewRequest(http.MethodGet, url, nil)
	(&movieController{movieService: fs}).GetAllMovies(ctx)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d (body %s)", w.Code, w.Body.String())
	}
	return fs
}

// GET /movie with searchText runs the combined search with the text's embedding.
func TestGetAllMoviesSearchTextUsesCombinedSearch(t *testing.T) {
	fs := runGetAllMovies(t, "/movie?searchText=dreams", func(ctx context.Context, s string) ([]float32, error) {
		return []float32{1, 2}, nil
	})
	if !fs.searchCalled || fs.listCalled || len(fs.gotEmbedding) != 2 || fs.gotText != "dreams" {
		t.Fatalf("got %+v", fs)
	}
}

// If the embedding fails, the combined search still runs, text-only.
func TestGetAllMoviesEmbeddingFailureFallsBackToText(t *testing.T) {
	fs := runGetAllMovies(t, "/movie?searchText=dreams", func(ctx context.Context, s string) ([]float32, error) {
		return nil, errors.New("down")
	})
	if !fs.searchCalled || fs.gotEmbedding != nil {
		t.Fatalf("got %+v", fs)
	}
}

// Without searchText, GET /movie lists movies page by page and embeds nothing.
func TestGetAllMoviesNoSearchTextListsMovies(t *testing.T) {
	fs := runGetAllMovies(t, "/movie", func(ctx context.Context, s string) ([]float32, error) {
		t.Fatal("embedQuery called without searchText")
		return nil, nil
	})
	if !fs.searchCalled || fs.gotText != "" || fs.gotEmbedding != nil {
		t.Fatalf("got %+v", fs)
	}
}
