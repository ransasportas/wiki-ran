package temporal

const (
	// TaskQueueWorkflow is where the Manager runs the WikiScanWorkflow.
	TaskQueueWorkflow = "wiki-workflow-tq"
	// TaskQueueScrape is where the Scraper service handles ScrapeActivity.
	TaskQueueScrape = "wiki-scrape-tq"
	// TaskQueueSave is where the Saver service handles SaveActivity.
	TaskQueueSave = "wiki-save-tq"
)

// WikiScanInput is the input to WikiScanWorkflow, started by the Manager.
type WikiScanInput struct {
	ScanID  string `json:"scan_id"`
	PageURL string `json:"page_url"`
}

// ScrapeResult is returned by ScrapeActivity and passed to SaveActivity.
type ScrapeResult struct {
	ScanID     string   `json:"scan_id"`
	LinkedURLs []string `json:"linked_urls"`
}

// SaveInput is the input to SaveActivity.
type SaveInput struct {
	ScanID     string   `json:"scan_id"`
	PageURL    string   `json:"page_url"`
	LinkedURLs []string `json:"linked_urls"`
}
