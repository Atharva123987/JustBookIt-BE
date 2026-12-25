package config

import (
	"log"
	"os"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

const (
	DefaultMongoDBName = "ticket-booking-system"
	DefaultFrontendURL = "https://just-book-it-ok.vercel.app"
)

type Config struct {
	Port         string
	MongoURI     string
	JWTSecret    string
	StripeSecret string

	VectorIndexName   string
	VectorMinScore    float64
	VectorScoreMargin float64

	// Embedding provider for GET /movie search (same model as the AI layer).
	OpenRouterAPIKey string
	EmbeddingModel   string
	EmbeddingAPIURL  string

	MongoDBName string
	FrontendURL string
}

// Global variable (exported so other packages can use it)
var AppConfig *Config

func InitConfig() {
	if err := godotenv.Load(); err != nil {
		log.Println("⚠️ No .env file found, using system environment")
	}

	AppConfig = &Config{
		Port:         getEnv("PORT", "3000"),
		MongoURI:     getEnv("MONGO_URI", "mongodb://localhost:27017"),
		JWTSecret:    getEnv("JWT_SECRET", "defaultsecret"),
		StripeSecret: getEnv("STRIPE_SECRET", "your-stripe-secret-key-here"),

		VectorIndexName:   getEnv("VECTOR_INDEX_NAME", "vector_index"),
		VectorMinScore:    getEnvFloat("VECTOR_MIN_SCORE", 0.55),
		VectorScoreMargin: getEnvFloat("VECTOR_SCORE_MARGIN", 0.03),

		OpenRouterAPIKey: getEnv("OPENROUTER_API_KEY", ""),
		EmbeddingModel:   getEnv("EMBEDDING_MODEL", ""),
		EmbeddingAPIURL:  getEnv("EMBEDDING_API_URL", "https://openrouter.ai/api/v1/embeddings"),

		MongoDBName: normalizeDBName(os.Getenv("MONGO_DB_NAME")),
		FrontendURL: normalizeFrontendURL(os.Getenv("FRONTEND_URL")),
	}
}

// DBName returns the configured Mongo database name, or the default if
// InitConfig has not been called.
func DBName() string {
	if AppConfig == nil {
		return DefaultMongoDBName
	}
	return normalizeDBName(AppConfig.MongoDBName)
}

// PaymentURL joins the configured frontend URL and path (e.g. "/payment/success"),
// using the default frontend URL if InitConfig has not been called.
func PaymentURL(path string) string {
	base := ""
	if AppConfig != nil {
		base = AppConfig.FrontendURL
	}
	return normalizeFrontendURL(base) + "/" + strings.TrimLeft(path, "/")
}

func normalizeDBName(name string) string {
	if name = strings.TrimSpace(name); name != "" {
		return name
	}
	return DefaultMongoDBName
}

func normalizeFrontendURL(url string) string {
	if url = strings.TrimRight(strings.TrimSpace(url), "/ \t\r\n"); url != "" {
		return url
	}
	return DefaultFrontendURL
}

func getEnv(key, fallback string) string {
	if value, exists := os.LookupEnv(key); exists {
		return value
	}
	return fallback
}

func getEnvFloat(key string, fallback float64) float64 {
	value, exists := os.LookupEnv(key)
	if !exists {
		return fallback
	}
	parsed, err := strconv.ParseFloat(value, 64)
	if err != nil {
		log.Printf("⚠️ Invalid float for %s=%q, using %v", key, value, fallback)
		return fallback
	}
	return parsed
}
