package wikipedia

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"golang.org/x/net/html"
)

type Parser struct {
	client *http.Client
}

func NewParser(timeout time.Duration) *Parser {
	return &Parser{
		client: &http.Client{Timeout: timeout},
	}
}

// FetchAndParse fetches a Wikipedia page and returns all unique article URLs it links to.
func (p *Parser) FetchAndParse(ctx context.Context, pageURL string) ([]string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, pageURL, nil)
	if err != nil {
		return nil, fmt.Errorf("building request: %w", err)
	}
	req.Header.Set("User-Agent", "temporal-wiki-scanner/1.0")

	resp, err := p.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetching page: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status %d for %s", resp.StatusCode, pageURL)
	}

	base, err := url.Parse(pageURL)
	if err != nil {
		return nil, fmt.Errorf("parsing base URL: %w", err)
	}

	seen := make(map[string]struct{})
	var links []string

	z := html.NewTokenizer(resp.Body)
	for {
		tt := z.Next()
		if tt == html.ErrorToken {
			break
		}
		if tt != html.StartTagToken && tt != html.SelfClosingTagToken {
			continue
		}
		tag, hasAttr := z.TagName()
		if !hasAttr || string(tag) != "a" {
			continue
		}

		href := extractHref(z)
		if !isArticleLink(href) {
			continue
		}

		abs := base.Scheme + "://" + base.Host + href
		if _, dup := seen[abs]; !dup {
			seen[abs] = struct{}{}
			links = append(links, abs)
		}
	}

	return links, nil
}

func extractHref(z *html.Tokenizer) string {
	for {
		key, val, more := z.TagAttr()
		if string(key) == "href" {
			return string(val)
		}
		if !more {
			break
		}
	}
	return ""
}

// IsWikipediaURL returns true if rawURL is a valid Wikipedia domain URL.
func IsWikipediaURL(rawURL string) bool {
	u, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	return strings.HasSuffix(u.Hostname(), ".wikipedia.org")
}

// isArticleLink returns true for Wikipedia article links like /wiki/Go_(programming_language).
// It excludes special pages (Special:, Help:, File:, Category:, etc.) by checking for colons.
func isArticleLink(href string) bool {
	return strings.HasPrefix(href, "/wiki/") && !strings.Contains(href, ":")
}
