package config

import (
	"os"
	"testing"
)

// load runs InitConfig with only the given values set for the variables under test.
func load(t *testing.T, env map[string]string) {
	t.Helper()
	for _, key := range []string{"MONGO_DB_NAME", "FRONTEND_URL"} {
		// Setenv first so the original value is restored after the test.
		t.Setenv(key, env[key])
		if _, ok := env[key]; !ok {
			os.Unsetenv(key)
		}
	}
	previous := AppConfig
	t.Cleanup(func() { AppConfig = previous })
	InitConfig()
}

func assertPaymentURLs(t *testing.T, base string) {
	t.Helper()
	for _, path := range []string{"/payment/success?bookingId=X", "/payment/cancel?bookingId=X"} {
		if got, want := PaymentURL(path), base+path; got != want {
			t.Errorf("PaymentURL(%q) = %q, want %q", path, got, want)
		}
	}
}

func TestDefaultsWhenUnset(t *testing.T) {
	load(t, nil)
	if AppConfig.MongoDBName != DefaultMongoDBName || DBName() != DefaultMongoDBName {
		t.Errorf("db name = %q / %q, want %q", AppConfig.MongoDBName, DBName(), DefaultMongoDBName)
	}
	if AppConfig.FrontendURL != "https://just-book-it-ok.vercel.app" {
		t.Errorf("FrontendURL = %q", AppConfig.FrontendURL)
	}
	assertPaymentURLs(t, "https://just-book-it-ok.vercel.app")
}

func TestDefaultsWithoutInitConfig(t *testing.T) {
	previous := AppConfig
	t.Cleanup(func() { AppConfig = previous })
	AppConfig = nil

	if got := DBName(); got != DefaultMongoDBName {
		t.Errorf("DBName() = %q, want %q", got, DefaultMongoDBName)
	}
	assertPaymentURLs(t, "https://just-book-it-ok.vercel.app")
}

func TestMongoDBName(t *testing.T) {
	for value, want := range map[string]string{
		"":           DefaultMongoDBName,
		"   ":        DefaultMongoDBName,
		"jbi-uat-qa": "jbi-uat-qa",
	} {
		load(t, map[string]string{"MONGO_DB_NAME": value})
		if got := DBName(); got != want {
			t.Errorf("MONGO_DB_NAME=%q: DBName() = %q, want %q", value, got, want)
		}
	}
}

func TestFrontendURL(t *testing.T) {
	for value, want := range map[string]string{
		"https://example-uat.vercel.app/":      "https://example-uat.vercel.app",
		"  https://example-uat.vercel.app//  ": "https://example-uat.vercel.app",
		" / ":                                  DefaultFrontendURL,
		"":                                     DefaultFrontendURL,
	} {
		load(t, map[string]string{"FRONTEND_URL": value})
		assertPaymentURLs(t, want)
	}
}
