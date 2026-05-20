package telemetry

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/DataDog/datadog-go/v5/statsd"
)

type Metrics struct {
	client statsd.ClientInterface
}

func NewMetrics(cfg Config) (*Metrics, error) {
	addr := os.Getenv("DD_DOGSTATSD_URL")
	if addr == "" {
		addr = fmt.Sprintf("%s:%s", cfg.AgentHost, cfg.StatsDPort)
	}

	namespace := ""
	if cfg.ServiceName != "" {
		namespace = strings.ReplaceAll(cfg.ServiceName, "-", "_") + "."
	}

	client, err := statsd.New(addr,
		statsd.WithNamespace(namespace),
		statsd.WithTags([]string{
			"service:" + cfg.ServiceName,
			"env:" + cfg.Environment,
			"version:" + cfg.Version,
		}),
	)
	if err != nil {
		return nil, fmt.Errorf("statsd client: %w", err)
	}

	return &Metrics{client: client}, nil
}

func (m *Metrics) Close() error {
	if m == nil || m.client == nil {
		return nil
	}
	return m.client.Close()
}

func (m *Metrics) RecordHTTPRequest(method, route string, statusCode int, duration time.Duration) {
	if m == nil || m.client == nil {
		return
	}
	tags := []string{
		"method:" + method,
		"route:" + route,
		fmt.Sprintf("status_code:%d", statusCode),
		fmt.Sprintf("status_class:%dxx", statusCode/100),
	}
	_ = m.client.Timing("http.request.duration", duration, tags, 1)
	_ = m.client.Incr("http.request.count", tags, 1)
}
