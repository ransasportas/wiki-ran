package temporal

import (
	"context"
	"fmt"
	"strings"

	"go.temporal.io/sdk/activity"
	"temporal-wiki/shared/wikipedia"
)

type ScrapeActivities struct {
	Parser *wikipedia.Parser
}

func (a *ScrapeActivities) ScrapeActivity(ctx context.Context, input WikiScanInput) (ScrapeResult, error) {
	if !isWikipediaURL(input.PageURL) {
		return ScrapeResult{}, newErrNotWikipedia(input.PageURL)
	}

	links, err := a.Parser.FetchAndParse(ctx, input.PageURL)
	if err != nil {
		return ScrapeResult{}, fmt.Errorf("parsing %s: %w", input.PageURL, err)
	}

	activity.RecordHeartbeat(ctx, fmt.Sprintf("found %d links", len(links)))

	return ScrapeResult{
		ScanID:     input.ScanID,
		LinkedURLs: links,
	}, nil
}

func isWikipediaURL(rawURL string) bool {
	return strings.Contains(rawURL, ".wikipedia.org/")
}
