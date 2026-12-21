package assets

import (
	"os"
	"regexp"
)

// BrowserDSN is a public project identifier. Never expose a backend DSN or token.
var browserIngest = regexp.MustCompile(`^https://[a-zA-Z0-9]+@o[0-9]+\.ingest(\.[a-z]{2})?\.sentry\.io/[0-9]+$`)

func BrowserDSN() string {
	dsn := os.Getenv("WEEVCRAFTS_SENTRY_BROWSER_DSN")
	if browserIngest.MatchString(dsn) {
		return dsn
	}
	return ""
}
func BrowserRelease() string     { return os.Getenv("SOURCE_COMMIT") }
func BrowserEnvironment() string { return os.Getenv("WECRATFS_ENV") }
