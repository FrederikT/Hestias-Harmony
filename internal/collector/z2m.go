package collector

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/hestias-harmony/hestias-harmony/internal/domain"
	"github.com/hestias-harmony/hestias-harmony/internal/ingest"
)

// Zigbee2MQTTParser translates Zigbee2MQTT MQTT topics and JSON payloads into
// vendor-neutral BatchItems without leaking Zigbee specifics into core domain logic (FR-007).
type Zigbee2MQTTParser struct {
	topicPrefix string
	mu          sync.RWMutex
	availByDev  map[string]string
}

func NewZigbee2MQTTParser(topicPrefix string) *Zigbee2MQTTParser {
	prefix := strings.Trim(strings.TrimSpace(topicPrefix), "/")
	if prefix == "" {
		prefix = "zigbee2mqtt"
	}
	return &Zigbee2MQTTParser{
		topicPrefix: prefix,
		availByDev:  make(map[string]string),
	}
}

// ParseMessage inspects a single MQTT topic + payload and returns zero or more
// normalized BatchItems. Bridge and control topics are ignored.
func (p *Zigbee2MQTTParser) ParseMessage(topic string, payload []byte, receivedAtUTC time.Time) []ingest.BatchItem {
	prefix := p.topicPrefix + "/"
	if !strings.HasPrefix(topic, prefix) {
		return nil
	}
	rel := strings.TrimPrefix(topic, prefix)
	if rel == "" || strings.HasPrefix(rel, "bridge") {
		return nil
	}

	// Handle <prefix>/<device>/availability
	if strings.HasSuffix(rel, "/availability") {
		dev := strings.TrimSuffix(rel, "/availability")
		if dev == "" || strings.Contains(dev, "/") {
			return nil
		}
		state := parseAvailability(payload)
		if state != "" {
			p.mu.Lock()
			p.availByDev[dev] = state
			p.mu.Unlock()
		}
		return nil
	}

	// Ignore /set, /get, or nested subtopics.
	if strings.Contains(rel, "/") {
		return nil
	}
	deviceID := rel

	var raw map[string]any
	if err := json.Unmarshal(payload, &raw); err != nil {
		return nil
	}

	var battery *float64
	if b, ok := asFloat64(raw["battery"]); ok && b >= 0 && b <= 100 {
		battery = &b
	}

	p.mu.RLock()
	avail := p.availByDev[deviceID]
	p.mu.RUnlock()
	if avail == "" {
		avail = "online"
	}

	obsTime := receivedAtUTC.UTC()
	tsMs := obsTime.UnixMilli()

	type metricSpec struct {
		jsonKey string
		metric  domain.MetricType
		unit    string
	}
	specs := []metricSpec{
		{jsonKey: "temperature", metric: domain.MetricTemperature, unit: "°C"},
		{jsonKey: "humidity", metric: domain.MetricRelativeHumidity, unit: "%"},
		{jsonKey: "co2", metric: domain.MetricCO2, unit: "ppm"},
		{jsonKey: "aqi", metric: domain.MetricAirQuality, unit: "aqi"},
		{jsonKey: "voc", metric: domain.MetricVOC, unit: "ppb"},
	}

	items := make([]ingest.BatchItem, 0, 2)
	for _, sp := range specs {
		val, ok := asFloat64(raw[sp.jsonKey])
		if !ok {
			continue
		}
		extID := fmt.Sprintf("z2m:%s:%s:%d", deviceID, sp.metric, tsMs)
		items = append(items, ingest.BatchItem{
			ExternalReadingID: &extID,
			ExternalDeviceID:  deviceID,
			ObservedAtUTC:     obsTime,
			MetricType:        string(sp.metric),
			RawValue:          val,
			Unit:              sp.unit,
			BatteryPercent:    battery,
			Availability:      avail,
		})
	}
	return items
}

func parseAvailability(payload []byte) string {
	trimmed := strings.TrimSpace(string(payload))
	if trimmed == "online" || trimmed == "offline" {
		return trimmed
	}
	var obj struct {
		State string `json:"state"`
	}
	if err := json.Unmarshal(payload, &obj); err == nil {
		s := strings.ToLower(strings.TrimSpace(obj.State))
		if s == "online" || s == "offline" {
			return s
		}
	}
	return ""
}

func asFloat64(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	default:
		return 0, false
	}
}
