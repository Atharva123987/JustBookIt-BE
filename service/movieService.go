package service

import (
	"errors"
	"log"
	"math"
	"regexp"
	"ticketBookingSystem/internal/config"
	"ticketBookingSystem/models"
	"ticketBookingSystem/repository"
	"time"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type MovieService interface {
	GetAllMovies(ctx *gin.Context, limit int, lastId string, searchText string) ([]models.Movie, error)
	SearchMovies(ctx *gin.Context, limit int, lastId string, searchText string, embedding []float32) ([]models.Movie, string, error)
	GetMovieDetails(ctx *gin.Context, movieId string) (*models.Movie, error)
	GetShowsByLocation(ctx *gin.Context, location *models.LocationMessage, movieId string, pageSize int, lastId string) ([]models.LocationWithShow, error)
	GetSeatingAvailability(ctx *gin.Context, showId string) (*models.Show, error)
}

type movieService struct {
	movieRepo     repository.MovieRepository
	knowledgeRepo repository.KnowledgeRepository
}

func NewMovieService(repo repository.MovieRepository, knowledgeRepo repository.KnowledgeRepository) MovieService {
	return &movieService{movieRepo: repo, knowledgeRepo: knowledgeRepo}
}

func (ms *movieService) GetMovieDetails(ctx *gin.Context, movieId string) (*models.Movie, error) {
	return ms.movieRepo.GetMovieById(ctx, movieId)
}

func (ms *movieService) GetAllMovies(ctx *gin.Context, limit int, lastId string, searchText string) ([]models.Movie, error) {
	if limit < 1 || limit > 100 {
		limit = 10
	}
	return ms.findMovies(ctx, limit, lastId, searchText)
}

func (ms *movieService) findMovies(ctx *gin.Context, limit int, lastId string, searchText string) ([]models.Movie, error) {
	filter := bson.M{}
	// Sort by _id so the "_id > lastId" cursor pages through every movie exactly once.
	opts := options.Find().SetLimit(int64(limit)).SetSort(bson.M{"_id": 1})

	if lastId != "" {
		id, err := primitive.ObjectIDFromHex(lastId)
		if err != nil {
			return nil, err
		}
		filter["_id"] = bson.M{"$gt": id}
	}
	if searchText != "" {
		// Escape regex metacharacters so user input is matched literally.
		pattern := regexp.QuoteMeta(searchText)
		filter["$or"] = bson.A{
			bson.M{"title": bson.M{"$regex": pattern, "$options": "i"}},
			bson.M{"description": bson.M{"$regex": pattern, "$options": "i"}},
		}
	}

	return ms.movieRepo.GetAllMovies(ctx, filter, opts)
}

// zeroCursor is the cursor handed out when a page was filled entirely by vector
// matches: the next page then starts the text results from the beginning.
const zeroCursor = "000000000000000000000000"

// SearchMovies merges vector matches and text matches without duplicates.
// Order: vector matches first (best score first, first page only), then text
// matches in _id order. Each page holds at most limit movies. lastId is the
// _id cursor of the text results; nextCursor is the _id of the last text movie
// returned (or zeroCursor if the page held only vector matches), so the next
// page continues the text results after it and never repeats a vector match. It is
// empty on the last page.
func (ms *movieService) SearchMovies(ctx *gin.Context, limit int, lastId string, searchText string, embedding []float32) ([]models.Movie, string, error) {
	if limit < 1 || limit > 100 {
		limit = 10
	}

	var vectorMovies []models.Movie
	if len(embedding) != 0 {
		// Vector search is best-effort: if it fails, fall back to text results only.
		vm, err := ms.vectorSearchMovies(ctx, embedding, limit)
		if err != nil {
			log.Println("Vector search failed, returning text results only:", err)
		} else {
			vectorMovies = vm
		}
	}

	// Fetch extra text rows to make up for vector duplicates that get dropped, plus one
	// to see whether there is a next page.
	textMovies, err := ms.findMovies(ctx, limit+len(vectorMovies)+1, lastId, searchText)
	if err != nil {
		return nil, "", err
	}

	movies, next := mergeSearchResults(vectorMovies, textMovies, limit, lastId == "")
	return movies, next, nil
}

// mergeSearchResults is the pure paging logic of SearchMovies. Vector movies are
// included only on the first page; on later pages they are just excluded from
// the text results because they were already returned.
func mergeSearchResults(vector, text []models.Movie, limit int, firstPage bool) ([]models.Movie, string) {
	seen := make(map[primitive.ObjectID]bool, len(vector)+len(text))
	movies := make([]models.Movie, 0, limit)
	for _, m := range vector {
		seen[m.ID] = true
		if firstPage && len(movies) < limit {
			movies = append(movies, m)
		}
	}
	lastText := zeroCursor
	hasMore := false
	for _, m := range text {
		if seen[m.ID] {
			continue
		}
		if len(movies) >= limit {
			hasMore = true
			break
		}
		seen[m.ID] = true
		movies = append(movies, m)
		lastText = m.ID.Hex()
	}
	if !hasMore {
		return movies, ""
	}
	return movies, lastText
}

// applyScoreMargin keeps chunks with score >= max(minScore, topScore-margin).
func applyScoreMargin(chunks []models.KnowledgeChunk, minScore, margin float64) []models.KnowledgeChunk {
	if len(chunks) == 0 {
		return chunks
	}
	top := chunks[0].Score
	for _, c := range chunks {
		if c.Score > top {
			top = c.Score
		}
	}
	cutoff := math.Max(minScore, top-margin)
	out := make([]models.KnowledgeChunk, 0, len(chunks))
	for _, c := range chunks {
		if c.Score >= cutoff {
			out = append(out, c)
		}
	}
	return out
}

// keepChunkSource reports whether a chunk belongs to a movie. Chunks saved
// before "source" was stored have an empty source and count as "movie".
func keepChunkSource(source string) bool {
	return source == "" || source == "movie"
}

// vectorSearchMovies finds the movies whose knowledge chunks are closest to the
// given embedding, ordered by similarity (best first).
func (ms *movieService) vectorSearchMovies(ctx *gin.Context, embedding []float32, limit int) ([]models.Movie, error) {
	chunks, err := ms.knowledgeRepo.VectorSearch(ctx, embedding, config.AppConfig.VectorIndexName, limit)
	if err != nil {
		return nil, err
	}
	if len(chunks) == 0 {
		log.Printf("ERROR vector search found nothing to compare with: check that the index %q exists on knowledge_chunks and that movie embeddings were generated", config.AppConfig.VectorIndexName)
		return []models.Movie{}, nil
	}
	if chunks[0].Score < config.AppConfig.VectorMinScore {
		log.Printf("vector search: best score %.3f is below the %.2f cutoff, no matches", chunks[0].Score, config.AppConfig.VectorMinScore)
	}
	chunks = applyScoreMargin(chunks, config.AppConfig.VectorMinScore, config.AppConfig.VectorScoreMargin)

	ids := make([]primitive.ObjectID, 0, len(chunks))
	for _, chunk := range chunks {
		if !keepChunkSource(chunk.Source) {
			continue
		}
		id, err := primitive.ObjectIDFromHex(chunk.SourceID)
		if err != nil {
			continue
		}
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return []models.Movie{}, nil
	}

	found, err := ms.movieRepo.GetAllMovies(ctx, bson.M{"_id": bson.M{"$in": ids}})
	if err != nil {
		return nil, err
	}

	byID := make(map[primitive.ObjectID]models.Movie, len(found))
	for _, movie := range found {
		byID[movie.ID] = movie
	}
	ordered := make([]models.Movie, 0, len(found))
	for _, id := range ids {
		if movie, ok := byID[id]; ok {
			ordered = append(ordered, movie)
			delete(byID, id)
		}
	}
	return ordered, nil
}

func (ms *movieService) GetShowsByLocation(ctx *gin.Context, location *models.LocationMessage, movieId string, pageSize int, lastId string) ([]models.LocationWithShow, error) {
	var locationsID []string
	var locations []*models.Location
	var err error
	if location.Lat != nil && location.Lng != nil {
		locations, err = ms.movieRepo.GetLocationByCoordinates(ctx, location, int64(pageSize), lastId)
		if err != nil {
			return nil, err
		}
		if len(locations) == 0 {
			return nil, nil
		}
		for _, location := range locations {
			locationsID = append(locationsID, location.ID.Hex())
		}
	}

	currentTimeEpoch := time.Now().Add(-time.Hour).UTC().Unix()

	sort := bson.M{"show_timing_epoch": 1}
	proj := bson.M{"_id": 1, "movie_id": 1, "movie_title": 1, "screen_number": 1, "show_timing_epoch": 1, "show_type": 1, "location_id": 1, "show_timing": 1, "price_label": 1}
	opts := options.Find().SetSort(sort).SetProjection(proj)
	filter := bson.M{
		"movie_id": movieId,
		"show_timing_epoch": bson.M{
			"$gte": currentTimeEpoch,
		},
	} // Show shows for next 3 days
	if len(locationsID) != 0 {
		filter["location_id"] = bson.M{"$in": locationsID}
	}
	shows, err := ms.movieRepo.GetShowsByFilter(ctx, filter, opts)
	if err != nil {
		return nil, err
	}

	// Process the results to include location details

	var response []models.LocationWithShow
	for _, location := range locations {
		responseShows := make([]models.Show, 0)
		if len(shows) == 0 {
			continue
		}
		for _, show := range shows {
			if show.LocationID == location.ID.Hex() {
				responseShows = append(responseShows, show)
			}
		}
		if len(responseShows) == 0 {
			continue
		}
		showMap := make(map[string][]models.Show)
		for _, show := range responseShows {
			// Show time is in epoch, convert to hours and minutes for display
			showTime := time.Unix(show.ShowTimingEpoch, 0).UTC()
			show.ShowTiming = &showTime
			show.ApplyDefaultPrice()
			showMap[show.ShowType] = append(showMap[show.ShowType], show)
		}
		var rs []map[string][]models.Show
		rs = append(rs, showMap)

		response = append(response, models.LocationWithShow{
			Location: *location,
			Shows:    rs,
		})

	}
	if len(response) == 0 {
		return nil, errors.New("no shows found for the given location and movie")
	}
	return response, nil
}

func (ms *movieService) GetSeatingAvailability(ctx *gin.Context, showId string) (*models.Show, error) {
	show, err := ms.movieRepo.GetShowById(ctx, showId)
	if err != nil {
		return nil, err
	}
	show.ApplyDefaultPrice()
	return show, nil
}
