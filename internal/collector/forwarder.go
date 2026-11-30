package collector

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/hestias-harmony/hestias-harmony/internal/ingest"
)

// Forwarder drains the local SQLite WAL spool in FIFO batches over HTTPS to hestia-core.
type Forwarder struct {
	targetURL  string
	token      string
	spool      *Spool
	httpClient *http.Client
	batchSize  int
	logger     *slog.Logger
}

type ForwarderConfig struct {
	TargetURL         string
	Token             string
	AllowInsecureHTTP bool
	BatchSize         int
	HTTPClient        *http.Client
	Logger            *slog.Logger
}

// NewForwarder validates target transport security (HTTPS mandatory for non-loopback targets
// unless AllowInsecureHTTP is explicitly enabled) and returns a resilient batch forwarder.
func NewForwarder(spool *Spool, cfg ForwarderConfig) (*Forwarder, error) {
	parsed, err := url.Parse(strings.TrimSpace(cfg.TargetURL))
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return nil, fmt.Errorf("invalid collector target URL %q", cfg.TargetURL)
	}
	if parsed.Scheme != "https" {
		if parsed.Scheme != "http" {
			return nil, fmt.Errorf("unsupported collector target scheme %q", parsed.Scheme)
		}
		if !cfg.AllowInsecureHTTP && !isLoopbackHost(parsed.Hostname()) {
			return nil, errors.New("HTTPS is required for non-loopback collector targets (set HESTIA_COLLECTOR_ALLOW_INSECURE_HTTP=true only for isolated local testing)")
		}
	}
	if strings.TrimSpace(cfg.Token) == "" {
		return nil, errors.New("collector bearer token is required")
	}

	batchSize := cfg.BatchSize
	if batchSize <= 0 || batchSize > ingest.MaxBatchSize {
		batchSize = 100
	}
	client := cfg.HTTPClient
	if client == nil {
		client = &http.Client{
			Timeout: 15 * time.Second,
			// Reject redirects so https->http downgrades or 301 POST->GET rewrites never drop batches.
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
	}

	return &Forwarder{
		targetURL:  parsed.String(),
		token:      cfg.Token,
		spool:      spool,
		httpClient: client,
		batchSize:  batchSize,
		logger:     cfg.Logger,
	}, nil
}

// FlushOnce attempts to send pending batches from the spool until empty or a transport/server
// error occurs. Records are only acknowledged (deleted) after HTTP 200/202 confirmation.
func (f *Forwarder) FlushOnce(ctx context.Context) (flushed int, err error) {
	for {
		records, err := f.spool.PeekBatch(ctx, f.batchSize)
		if err != nil {
			return flushed, fmt.Errorf("peek spool: %w", err)
		}
		if len(records) == 0 {
			return flushed, nil
		}

		// Group contiguous records by sourceSystem for clean batch attribution.
		source := records[0].SourceSystem
		items := make([]ingest.BatchItem, 0, len(records))
		ids := make([]int64, 0, len(records))
		for _, r := range records {
			if r.SourceSystem != source {
				break
			}
			items = append(items, r.Item)
			ids = append(ids, r.ID)
		}

		body, err := json.Marshal(ingest.BatchRequest{
			SourceSystem: source,
			Observations: items,
		})
		if err != nil {
			return flushed, fmt.Errorf("marshal batch: %w", err)
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodPost, f.targetURL, bytes.NewReader(body))
		if err != nil {
			return flushed, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+f.token)

		resp, err := f.httpClient.Do(req)
		if err != nil {
			return flushed, fmt.Errorf("send ingest batch: %w", err)
		}
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		resp.Body.Close()

		if resp.StatusCode != http.StatusAccepted && resp.StatusCode != http.StatusOK {
			return flushed, fmt.Errorf("ingest endpoint returned HTTP %d", resp.StatusCode)
		}

		if err := f.spool.Ack(ctx, ids); err != nil {
			return flushed, fmt.Errorf("ack spool batch: %w", err)
		}
		flushed += len(ids)
	}
}

// Run flushes the spool periodically with exponential backoff on failures until ctx is cancelled.
func (f *Forwarder) Run(ctx context.Context, baseInterval time.Duration) {
	if baseInterval < time.Second {
		baseInterval = 5 * time.Second
	}
	backoff := baseInterval
	maxBackoff := 60 * time.Second
	if baseInterval > maxBackoff {
		maxBackoff = baseInterval
	}

	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
			n, err := f.FlushOnce(ctx)
			if err != nil {
				if f.logger != nil {
					f.logger.Warn("collector flush deferred; retaining items in SQLite WAL spool", "err", err, "retryIn", backoff.String())
				}
				backoff *= 2
				if backoff > maxBackoff {
					backoff = maxBackoff
				}
				continue
			}
			backoff = baseInterval
			if n > 0 && f.logger != nil {
				f.logger.Info("flushed spooled observations", "count", n)
			}
		}
	}
}

func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
