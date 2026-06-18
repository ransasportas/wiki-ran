// Package e2e runs end-to-end tests against the full docker-compose stack.
//
// By default, TestMain starts the stack automatically. Set E2E_NO_SETUP=1 to
// skip docker-compose management and connect to an already-running stack.
//
// Run:
//
//	go test ./e2e/... -v -timeout 10m
package e2e_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	managerURL   = "http://localhost:8081"
	composeFile  = "../deploy/docker-compose.yml"
	pollInterval = 2 * time.Second
	scanTimeout  = 3 * time.Minute
)

// ScanResponse mirrors the JSON shape returned by the Manager API.
type ScanResponse struct {
	ScanID     string   `json:"scan_id"`
	PageURL    string   `json:"page_url"`
	Status     string   `json:"status"`
	LinkedURLs []string `json:"linked_urls"`
}

// TestMain starts and tears down the docker-compose stack around the suite.
// Set E2E_NO_SETUP=1 to connect to an already-running stack instead.
func TestMain(m *testing.M) {
	os.Exit(run(m))
}

func run(m *testing.M) int {
	if os.Getenv("E2E_NO_SETUP") == "" {
		fmt.Println("==> building and starting docker-compose stack (this may take a few minutes on first run)…")
		if err := dockerCompose("up", "--build", "-d"); err != nil {
			fmt.Fprintln(os.Stderr, "docker-compose up failed:", err)
			return 1
		}
		defer func() {
			fmt.Println("==> tearing down stack…")
			dockerCompose("down", "-v") //nolint:errcheck
		}()
	}

	fmt.Println("==> waiting for manager /healthz…")
	if err := waitForHTTP(managerURL+"/healthz", 4*time.Minute); err != nil {
		fmt.Fprintln(os.Stderr, "manager never became healthy:", err)
		return 1
	}
	// Give Temporal and the workers extra time to finish registering.
	fmt.Println("==> manager healthy — pausing 15 s for workers to register…")
	time.Sleep(15 * time.Second)

	fmt.Println("==> running tests…")
	return m.Run()
}

// ─── Tests ────────────────────────────────────────────────────────────────────

// TestStatusTransitions verifies that a scan moves from "running" (on POST)
// through to "done" (visible on GET after the workflow completes).
func TestStatusTransitions(t *testing.T) {
	resp := submitScan(t, "https://en.wikipedia.org/wiki/Go_(programming_language)")

	assert.Equal(t, "running", resp.Status,
		"POST /api/v1/scans should return status=running immediately")
	assert.NotEmpty(t, resp.ScanID, "response must include a scan_id")
	assert.Equal(t, "https://en.wikipedia.org/wiki/Go_(programming_language)", resp.PageURL)

	final := pollUntilDone(t, resp.ScanID)
	assert.Equal(t, "done", final.Status, "scan must reach status=done")
	t.Logf("scan completed: %d links discovered", len(final.LinkedURLs))
}

// TestResultsNonEmpty verifies that discovered links are stored in Postgres
// and are valid Wikipedia article URLs.
func TestResultsNonEmpty(t *testing.T) {
	resp := submitScan(t, "https://en.wikipedia.org/wiki/Temporal_logic")
	final := pollUntilDone(t, resp.ScanID)

	require.Equal(t, "done", final.Status)
	assert.NotEmpty(t, final.LinkedURLs,
		"at least one linked article URL should be stored in Postgres")

	for _, u := range final.LinkedURLs {
		assert.Contains(t, u, ".wikipedia.org/wiki/",
			"every stored URL must be a Wikipedia article link, got %q", u)
		// The path after /wiki/ must not contain `:` — colons indicate
		// non-article namespaces like Special:, File:, Help:, Category:.
		// (The `https:` scheme contains a colon, so only check the path.)
		parts := strings.SplitN(u, "/wiki/", 2)
		if len(parts) == 2 {
			assert.NotContains(t, parts[1], ":",
				"article path should not contain a colon (namespace indicator), got %q", u)
		}
	}

	t.Logf("found %d linked articles for Temporal_logic", len(final.LinkedURLs))
}

// TestFaultTolerance stops scraper-1, submits a scan, and asserts the workflow
// completes on the surviving scraper-2 replica.
func TestFaultTolerance(t *testing.T) {
	if os.Getenv("E2E_NO_SETUP") != "" {
		t.Skip("fault-tolerance test requires docker-compose control; unset E2E_NO_SETUP to enable")
	}

	t.Log("stopping scraper-1 to simulate a crash…")
	require.NoError(t, dockerCompose("stop", "scraper-1"),
		"failed to stop scraper-1")

	t.Cleanup(func() {
		t.Log("restarting scraper-1…")
		dockerCompose("start", "scraper-1") //nolint:errcheck — best-effort restore
	})

	// Submit a scan while scraper-1 is down.
	resp := submitScan(t, "https://en.wikipedia.org/wiki/Distributed_computing")
	t.Logf("scan %s submitted with scraper-1 stopped", resp.ScanID)

	final := pollUntilDone(t, resp.ScanID)

	assert.Equal(t, "done", final.Status,
		"workflow must complete on scraper-2 even with scraper-1 down")
	assert.NotEmpty(t, final.LinkedURLs,
		"results must still be written to Postgres by saver")

	t.Logf("fault-tolerance confirmed: %d links found via scraper-2", len(final.LinkedURLs))
}

// TestConcurrentScans submits several scans simultaneously and asserts every
// one reaches status=done with non-empty results.
func TestConcurrentScans(t *testing.T) {
	pages := []string{
		"https://en.wikipedia.org/wiki/Byzantine_fault",
		"https://en.wikipedia.org/wiki/CAP_theorem",
		"https://en.wikipedia.org/wiki/Raft_(algorithm)",
		"https://en.wikipedia.org/wiki/Consensus_(computer_science)",
	}

	// Submit all scans sequentially from the test goroutine.
	scanIDs := make([]string, len(pages))
	for i, page := range pages {
		scanIDs[i] = submitScan(t, page).ScanID
		t.Logf("submitted scan[%d] = %s (%s)", i, scanIDs[i], page)
	}

	// Poll all scans concurrently; report results via channel to keep
	// all assertions on the test goroutine (required by Go's testing package).
	type pollResult struct {
		idx      int
		scan     ScanResponse
		timedOut bool
	}
	ch := make(chan pollResult, len(scanIDs))

	var wg sync.WaitGroup
	for i, id := range scanIDs {
		wg.Add(1)
		go func(idx int, scanID string) {
			defer wg.Done()
			deadline := time.Now().Add(scanTimeout)
			for time.Now().Before(deadline) {
				resp, err := http.Get(fmt.Sprintf("%s/api/v1/scans/%s", managerURL, scanID))
				if err != nil {
					time.Sleep(pollInterval)
					continue
				}
				var s ScanResponse
				json.NewDecoder(resp.Body).Decode(&s) //nolint:errcheck
				resp.Body.Close()
				if s.Status == "done" || s.Status == "failed" {
					ch <- pollResult{idx: idx, scan: s}
					return
				}
				time.Sleep(pollInterval)
			}
			ch <- pollResult{idx: idx, timedOut: true}
		}(i, id)
	}

	// Close the channel once all goroutines finish so we can range over it.
	go func() { wg.Wait(); close(ch) }()

	for r := range ch {
		page := pages[r.idx]
		if r.timedOut {
			t.Errorf("scan[%d] (%s) timed out after %s", r.idx, page, scanTimeout)
			continue
		}
		t.Logf("scan[%d] (%s): status=%s links=%d", r.idx, page, r.scan.Status, len(r.scan.LinkedURLs))
		assert.Equal(t, "done", r.scan.Status,
			"scan[%d] (%s) should be done", r.idx, page)
		assert.NotEmpty(t, r.scan.LinkedURLs,
			"scan[%d] (%s) should have results", r.idx, page)
	}
}

// ─── Helpers ──────────────────────────────────────────────────────────────────

// submitScan POSTs a scan request and returns the parsed response.
// Fails the test immediately if the request or decoding fails.
func submitScan(t *testing.T, pageURL string) ScanResponse {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"page_url": pageURL})
	resp, err := http.Post(managerURL+"/api/v1/scans", "application/json", bytes.NewReader(body))
	require.NoError(t, err, "POST /api/v1/scans failed")
	defer resp.Body.Close()
	require.Equal(t, http.StatusAccepted, resp.StatusCode,
		"expected 202 Accepted, got %d for %s", resp.StatusCode, pageURL)

	var scan ScanResponse
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&scan))
	return scan
}

// pollUntilDone polls GET /api/v1/scans/:id until status is "done" or "failed",
// or until scanTimeout elapses (at which point the test is failed).
// Must be called from the test goroutine.
func pollUntilDone(t *testing.T, scanID string) ScanResponse {
	t.Helper()
	deadline := time.Now().Add(scanTimeout)
	for time.Now().Before(deadline) {
		resp, err := http.Get(fmt.Sprintf("%s/api/v1/scans/%s", managerURL, scanID))
		require.NoError(t, err, "GET /api/v1/scans/%s failed", scanID)

		var scan ScanResponse
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&scan))
		resp.Body.Close()

		t.Logf("  poll %s: status=%s links=%d", scanID, scan.Status, len(scan.LinkedURLs))
		switch scan.Status {
		case "done":
			return scan
		case "failed":
			t.Fatalf("scan %s reached status=failed", scanID)
		}
		time.Sleep(pollInterval)
	}
	t.Fatalf("scan %s did not complete within %s", scanID, scanTimeout)
	return ScanResponse{} // unreachable
}

// waitForHTTP polls url until it returns HTTP 200 or timeout elapses.
func waitForHTTP(url string, timeout time.Duration) error {
	client := &http.Client{Timeout: 3 * time.Second}
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		resp, err := client.Get(url)
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return nil
			}
		}
		time.Sleep(3 * time.Second)
	}
	return fmt.Errorf("service at %s not ready after %s", url, timeout)
}

// dockerCompose runs `docker compose -f <composeFile> <args...>`.
func dockerCompose(args ...string) error {
	cmd := exec.Command("docker", append([]string{"compose", "-f", composeFile}, args...)...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}
