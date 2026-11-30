package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
	"github.com/hestias-harmony/hestias-harmony/internal/collector"
	"github.com/hestias-harmony/hestias-harmony/internal/domain"
	"github.com/hestias-harmony/hestias-harmony/internal/ingest"
	"github.com/hestias-harmony/hestias-harmony/internal/synthetic"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	targetURL := strings.TrimSpace(os.Getenv("HESTIA_COLLECTOR_TARGET_URL"))
	token := strings.TrimSpace(os.Getenv("HESTIA_COLLECTOR_TOKEN"))
	spoolPath := envOrDefault("HESTIA_COLLECTOR_SPOOL_PATH", "./data/collector-spool.db")
	maxBytes := envInt64OrDefault("HESTIA_COLLECTOR_SPOOL_MAX_BYTES", 64*1024*1024)
	flushSec := envInt64OrDefault("HESTIA_COLLECTOR_FLUSH_INTERVAL_SECONDS", 10)
	allowInsecure := strings.EqualFold(strings.TrimSpace(os.Getenv("HESTIA_COLLECTOR_ALLOW_INSECURE_HTTP")), "true")
	sourceMode := strings.ToLower(envOrDefault("HESTIA_COLLECTOR_SOURCE", "mqtt"))

	spool, err := collector.OpenSpool(spoolPath, maxBytes)
	if err != nil {
		logger.Error("failed to open SQLite WAL spool", "err", err)
		os.Exit(1)
	}
	defer spool.Close()

	fwd, err := collector.NewForwarder(spool, collector.ForwarderConfig{
		TargetURL:         targetURL,
		Token:             token,
		AllowInsecureHTTP: allowInsecure,
		Logger:            logger,
	})
	if err != nil {
		logger.Error("failed to initialize collector forwarder", "err", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var fwdWG sync.WaitGroup
	fwdWG.Add(1)
	go func() {
		defer fwdWG.Done()
		fwd.Run(ctx, time.Duration(flushSec)*time.Second)
	}()

	switch sourceMode {
	case "synthetic":
		logger.Info("hestia-collector running in synthetic source mode", "spool", spoolPath)
		runSyntheticCollector(ctx, spool, logger)
	case "mqtt":
		brokerURL := envOrDefault("HESTIA_MQTT_BROKER_URL", "tcp://localhost:1883")
		topicPrefix := envOrDefault("HESTIA_MQTT_TOPIC_PREFIX", "zigbee2mqtt")
		if err := runMQTTCollector(ctx, brokerURL, topicPrefix, spool, logger); err != nil {
			logger.Error("mqtt collector failed", "err", err)
			stop()
			fwdWG.Wait()
			os.Exit(1)
		}
	default:
		logger.Error("unsupported HESTIA_COLLECTOR_SOURCE (use mqtt or synthetic)", "source", sourceMode)
		stop()
		fwdWG.Wait()
		os.Exit(1)
	}

	// Wait for background forwarder goroutine before final flush and spool close.
	fwdWG.Wait()
	flushCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, _ = fwd.FlushOnce(flushCtx)
	logger.Info("hestia-collector stopped cleanly")
}

func runMQTTCollector(ctx context.Context, brokerURL, topicPrefix string, spool *collector.Spool, logger *slog.Logger) error {
	parser := collector.NewZigbee2MQTTParser(topicPrefix)

	opts := mqtt.NewClientOptions().
		AddBroker(brokerURL).
		SetClientID("hestia-collector-" + strconv.FormatInt(time.Now().UnixNano(), 36)).
		SetAutoReconnect(true).
		SetCleanSession(true)

	if user := strings.TrimSpace(os.Getenv("HESTIA_MQTT_USERNAME")); user != "" {
		opts.SetUsername(user)
		opts.SetPassword(os.Getenv("HESTIA_MQTT_PASSWORD"))
	}

	subscribeTopic := strings.Trim(topicPrefix, "/") + "/#"
	opts.OnConnect = func(c mqtt.Client) {
		logger.Info("connected to MQTT broker", "broker", brokerURL, "topic", subscribeTopic)
		tok := c.Subscribe(subscribeTopic, 1, func(_ mqtt.Client, msg mqtt.Message) {
			items := parser.ParseMessage(msg.Topic(), msg.Payload(), time.Now().UTC())
			for _, item := range items {
				if err := spool.Enqueue(ctx, "zigbee2mqtt", item); err != nil {
					logger.Warn("failed to enqueue mqtt observation", "err", err)
				}
			}
		})
		if tok.Wait() && tok.Error() != nil {
			logger.Error("mqtt subscribe failed", "err", tok.Error())
		}
	}

	client := mqtt.NewClient(opts)
	if tok := client.Connect(); tok.Wait() && tok.Error() != nil {
		return fmt.Errorf("connect mqtt %s: %w", brokerURL, tok.Error())
	}
	defer client.Disconnect(500)

	<-ctx.Done()
	return nil
}

func runSyntheticCollector(ctx context.Context, spool *collector.Spool, logger *slog.Logger) {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case ts := <-ticker.C:
			utc := ts.UTC().Truncate(time.Second)
			for _, spec := range synthetic.DefaultTemperatureOnlySpecs {
				extID := fmt.Sprintf("synth-col:%s:%d", spec.DeviceID, utc.Unix())
				if err := spool.Enqueue(ctx, "synthetic-collector", ingest.BatchItem{
					ExternalReadingID: &extID,
					ExternalDeviceID:  spec.DeviceID,
					ObservedAtUTC:     utc,
					MetricType:        string(domain.MetricTemperature),
					RawValue:          synthetic.SimulateTemperature(spec, utc),
					Unit:              "°C",
					Availability:      "online",
				}); err != nil {
					logger.Warn("failed to enqueue synthetic observation", "err", err)
				}
			}
		}
	}
}

func envOrDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func envInt64OrDefault(key string, fallback int64) int64 {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n <= 0 {
		return fallback
	}
	return n
}
