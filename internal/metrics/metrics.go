package metrics

import (
	"fmt"
	"strings"
	"sync/atomic"
)

type Metrics struct {
	FeedFetchTotal       atomic.Uint64
	FeedFetchErrorTotal  atomic.Uint64
	ItemsSeenTotal       atomic.Uint64
	ItemsSentTotal       atomic.Uint64
	ItemsDedupedTotal    atomic.Uint64
	WebhookErrorTotal    atomic.Uint64
	WebhookRetryTotal    atomic.Uint64
	ConfigReloadTotal    atomic.Uint64
	ConfigReloadErrTotal atomic.Uint64
}

func (m *Metrics) Prometheus() string {
	var b strings.Builder
	writeCounter(&b, "rssd_feed_fetch_total", m.FeedFetchTotal.Load())
	writeCounter(&b, "rssd_feed_fetch_error_total", m.FeedFetchErrorTotal.Load())
	writeCounter(&b, "rssd_items_seen_total", m.ItemsSeenTotal.Load())
	writeCounter(&b, "rssd_items_sent_total", m.ItemsSentTotal.Load())
	writeCounter(&b, "rssd_items_deduped_total", m.ItemsDedupedTotal.Load())
	writeCounter(&b, "rssd_webhook_error_total", m.WebhookErrorTotal.Load())
	writeCounter(&b, "rssd_webhook_retry_total", m.WebhookRetryTotal.Load())
	writeCounter(&b, "rssd_config_reload_total", m.ConfigReloadTotal.Load())
	writeCounter(&b, "rssd_config_reload_error_total", m.ConfigReloadErrTotal.Load())
	return b.String()
}

func writeCounter(b *strings.Builder, name string, v uint64) {
	fmt.Fprintf(b, "# TYPE %s counter\n%s %d\n", name, name, v)
}
