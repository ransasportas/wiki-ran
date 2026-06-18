package temporal

import sdktemporal "go.temporal.io/sdk/temporal"

// newErrNotWikipedia returns a non-retryable ApplicationError so Temporal
// stops retrying immediately when a URL is not a Wikipedia article.
func newErrNotWikipedia(pageURL string) error {
	return sdktemporal.NewNonRetryableApplicationError(
		"URL is not a Wikipedia article: "+pageURL,
		"ErrNotWikipedia",
		nil,
	)
}
