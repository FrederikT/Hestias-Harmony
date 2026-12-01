package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/hestias-harmony/hestias-harmony/internal/outbound"
	"github.com/hestias-harmony/hestias-harmony/internal/storage"
)

// handleSentinelStatus returns non-secret operational telemetry for the optional
// Persephone's Sentinel outbound adapter (ADR 0004 / Milestone 6).
func (s *Server) handleSentinelStatus(w http.ResponseWriter, _ *http.Request) {
	if s.forwarder == nil {
		writeJSON(w, http.StatusOK, outbound.NoopForwarder{}.Status())
		return
	}
	writeJSON(w, http.StatusOK, s.forwarder.Status())
}

// handleUpdateSensorForwarding configures per-sensor opt-in for optional
// Persephone's Sentinel outbound forwarding (Milestone 6).
func (s *Server) handleUpdateSensorForwarding(w http.ResponseWriter, r *http.Request) {
	sensorID, err := uuid.Parse(r.PathValue("sensorId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid sensorId")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBodyBytes)
	var req struct {
		SentinelForwardEnabled   bool    `json:"sentinelForwardEnabled"`
		SentinelExternalDeviceID *string `json:"sentinelExternalDeviceId"`
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	var extID *string
	if req.SentinelExternalDeviceID != nil {
		trimmed := strings.TrimSpace(*req.SentinelExternalDeviceID)
		if !utf8.ValidString(trimmed) || utf8.RuneCountInString(trimmed) > maxMetaLen {
			writeError(w, http.StatusBadRequest, "sentinelExternalDeviceId must be valid UTF-8 and <= 128 characters")
			return
		}
		for _, r := range trimmed {
			if r < 0x20 || r == 0x7f {
				writeError(w, http.StatusBadRequest, "sentinelExternalDeviceId must not contain control characters")
				return
			}
		}
		if trimmed != "" {
			extID = &trimmed
		}
	}

	updated, err := s.repo.UpdateSensorForwarding(r.Context(), sensorID, req.SentinelForwardEnabled, extID)
	if errors.Is(err, storage.ErrNotFound) {
		writeError(w, http.StatusNotFound, "sensor not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update sensor forwarding")
		return
	}
	s.auditInfo("sensor_sentinel_forwarding_updated", "sensorId", sensorID.String(), "enabled", updated.SentinelForwardEnabled)
	writeJSON(w, http.StatusOK, updated)
}
