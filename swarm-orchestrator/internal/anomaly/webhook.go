package anomaly

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"time"

	"github.com/rs/zerolog/log"
)

// deliverWebhook POSTs the anomaly event to ANOMALY_WEBHOOK_URL if set.
func deliverWebhook(ev AnomalyEvent) {
	url := os.Getenv("ANOMALY_WEBHOOK_URL")
	if url == "" {
		return
	}
	b, err := json.Marshal(ev)
	if err != nil {
		return
	}
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Post(url, "application/json", bytes.NewReader(b))
	if err != nil {
		log.Warn().Err(err).Str("url", url).Msg("anomaly webhook delivery failed")
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		log.Warn().Int("status", resp.StatusCode).Str("url", url).Msg("anomaly webhook returned error")
	}
}
