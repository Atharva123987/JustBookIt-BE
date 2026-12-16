package controller

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strconv"
	apiresponse "ticketBookingSystem/internal/apiResponse"
	"ticketBookingSystem/internal/config"
	"ticketBookingSystem/internal/embedding"
	"ticketBookingSystem/models"
	"ticketBookingSystem/service"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

type MovieController interface {
	GetAllMovies(ctx *gin.Context)
	SearchMovies(ctx *gin.Context)
	GetMovieDetails(ctx *gin.Context)
	GetMovieShows(ctx *gin.Context)
	GetSeatingAvailability(ctx *gin.Context)
}

// embedQuery embeds a GET /movie search text. A variable so tests can stub it.
var embedQuery = func(ctx context.Context, text string) ([]float32, error) {
	if config.AppConfig == nil {
		return nil, embedding.ErrNotConfigured
	}
	c := config.AppConfig
	return embedding.NewClient(c.EmbeddingAPIURL, c.OpenRouterAPIKey, c.EmbeddingModel).Embed(ctx, text)
}

type movieController struct {
	movieService service.MovieService
}

func (mc *movieController) GetAllMovies(ctx *gin.Context) {
	limit, _ := strconv.Atoi(ctx.DefaultQuery("pageSize", "10"))
	lastID := ctx.DefaultQuery("lastId", "")

	searchText := ctx.DefaultQuery("searchText", "")
	if searchText != "" {
		// Combined text + vector search. The embedding is best-effort: without
		// one, SearchMovies returns the text matches only.
		embedding, err := embedQuery(ctx.Request.Context(), searchText)
		if err != nil {
			log.Println("GET /movie: no embedding for search text, text search only:", err)
			embedding = nil
		}
		movies, nextCursor, err := mc.movieService.SearchMovies(ctx, limit, lastID, searchText, embedding)
		if err != nil {
			apiresponse.NewErrorResponse(ctx, err, http.StatusBadRequest)
			return
		}
		apiresponse.NewSuccessResponse(ctx, gin.H{"movies": movies, "nextCursor": nextCursor}, http.StatusOK)
		return
	}
	movies, err := mc.movieService.GetAllMovies(ctx, limit, lastID, searchText)
	if err != nil {
		apiresponse.NewErrorResponse(ctx, err, http.StatusBadRequest)
		return
	}
	nextCursor := ""
	if len(movies) != 0 {
		nextCursor = movies[len(movies)-1].ID.Hex()
	}
	resp := gin.H{"movies": movies, "nextCursor": nextCursor}
	apiresponse.NewSuccessResponse(ctx, resp, http.StatusOK)
}

type searchMoviesRequest struct {
	SearchText string    `json:"searchText"`
	PageSize   int       `json:"pageSize"`
	LastID     string    `json:"lastId"`
	Embedding  []float32 `json:"embedding"`
}

// SearchMovies combines the existing text search with a vector search over
// knowledge_chunks. Text results come first, then vector results. The response
// has the same shape as GetAllMovies.
func (mc *movieController) SearchMovies(ctx *gin.Context) {
	var body searchMoviesRequest
	if err := ctx.ShouldBindJSON(&body); err != nil {
		apiresponse.NewErrorResponse(ctx, err, http.StatusBadRequest)
		return
	}

	movies, nextCursor, err := mc.movieService.SearchMovies(ctx, body.PageSize, body.LastID, body.SearchText, body.Embedding)
	if err != nil {
		apiresponse.NewErrorResponse(ctx, err, http.StatusBadRequest)
		return
	}
	resp := gin.H{"movies": movies, "nextCursor": nextCursor}
	apiresponse.NewSuccessResponse(ctx, resp, http.StatusOK)
}

func (mc *movieController) GetMovieDetails(ctx *gin.Context) {
	movieID := ctx.Param("movieId")
	if movieID == "" {
		apiresponse.NewErrorResponse(ctx, errors.New("movie id is required"), http.StatusBadRequest)
		return
	}
	movie, err := mc.movieService.GetMovieDetails(ctx, movieID)
	if err != nil {
		apiresponse.NewErrorResponse(ctx, err, http.StatusBadRequest)
		return
	}
	apiresponse.NewSuccessResponse(ctx, gin.H{"movie": movie}, http.StatusOK)
}

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true }, // allow all origins
}

func (mc *movieController) GetMovieShows(ctx *gin.Context) {
	movieID := ctx.Param("movieId")
	if movieID == "" {
		apiresponse.NewErrorResponse(ctx, errors.New("movie id is required"), http.StatusBadRequest)
		return
	}
	lngString := ctx.GetString("lng")
	if lngString == "" {
		apiresponse.NewErrorResponse(ctx, errors.New("location lng is required"), http.StatusBadRequest)
		return
	}
	latString := ctx.GetString("lat")
	if latString == "" {
		apiresponse.NewErrorResponse(ctx, errors.New("location lat is required"), http.StatusBadRequest)
		return
	}
	locationInfo := &models.LocationMessage{}
	if latString != "" && lngString != "" {
		lng, err := strconv.ParseFloat(lngString, 64)
		if err != nil {
			apiresponse.NewErrorResponse(ctx, errors.New("invalid longitude"), http.StatusBadRequest)
			return
		}
		lat, err := strconv.ParseFloat(latString, 64)
		if err != nil {
			apiresponse.NewErrorResponse(ctx, errors.New("invalid latitude"), http.StatusBadRequest)
			return
		}
		locationInfo = &models.LocationMessage{
			Lat: &lat,
			Lng: &lng,
		}
	}

	limit, _ := strconv.Atoi(ctx.DefaultQuery("pageSize", "10"))
	lastID := ctx.DefaultQuery("lastId", "")
	// Read messages from client

	// Fetch nearby movie shows using location message
	shows, err := mc.movieService.GetShowsByLocation(ctx, locationInfo, movieID, limit, lastID)
	if err != nil {
		log.Println("Error fetching movie shows:", err)
		apiresponse.NewErrorResponse(ctx, err, http.StatusBadRequest)
		return
	}
	apiresponse.NewSuccessResponse(ctx, shows, http.StatusOK)
}
func (mc *movieController) GetSeatingAvailability(ctx *gin.Context) {
	showId := ctx.Param("showId")
	if showId == "" {
		apiresponse.NewErrorResponse(ctx, errors.New("movie id is required"), http.StatusBadRequest)
		return
	}

	show, err := mc.movieService.GetSeatingAvailability(ctx, showId)
	if err != nil {
		log.Println("Error fetching seating availability:", err)
		apiresponse.NewErrorResponse(ctx, err, http.StatusBadRequest)
		return
	}
	apiresponse.NewSuccessResponse(ctx, show, http.StatusOK)
}

func NewMovieController(movieService service.MovieService) MovieController {
	return &movieController{
		movieService: movieService,
	}
}
