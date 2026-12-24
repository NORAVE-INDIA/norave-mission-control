package app_test

import (
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/joho/godotenv"
)

// readStoreEnv is the store's own .env with its logins pointed at the database this run uses. Read plainly, a run on
// the test database would still write its orders wherever the store's .env points (it did, on 24 Dec 2026).
func readStoreEnv() (map[string]string, error) {
	env, err := godotenv.Read(filepath.Join("..", "..", "..", "..", "norave-store", "backend", ".env"))
	if err != nil {
		return nil, err
	}
	for _, key := range []string{"DATABASE_URL", "MIGRATION_DATABASE_URL"} {
		if env[key], err = onDatabaseOf(env[key], os.Getenv(key)); err != nil {
			return nil, err
		}
	}
	return env, nil
}

// onDatabaseOf keeps the login of one address and takes the server and database of the other.
func onDatabaseOf(login, database string) (string, error) {
	if login == "" || database == "" {
		return login, nil
	}
	l, err := url.Parse(login)
	if err != nil {
		return "", err
	}
	d, err := url.Parse(database)
	if err != nil {
		return "", err
	}
	d.User = l.User
	return d.String(), nil
}

func TestOnDatabaseOf(t *testing.T) {
	for _, c := range []struct{ login, database, want string }{
		{"postgres://store@a:1/dev?sslmode=require", "postgres://mc:x@b:2/test?sslmode=disable", "postgres://store@b:2/test?sslmode=disable"},
		{"postgres://store@a/dev", "", "postgres://store@a/dev"},
		{"", "postgres://mc@b/test", ""},
	} {
		if got, err := onDatabaseOf(c.login, c.database); err != nil || got != c.want {
			t.Errorf("onDatabaseOf(%q, %q) = %q, %v, want %q", c.login, c.database, got, err, c.want)
		}
	}
}
