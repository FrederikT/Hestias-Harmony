import { FormEvent, useCallback, useEffect, useState } from 'react';
import { apiClient } from '../api/client';
import type { Sensor, SensorCalibration, SentinelForwarderStatus, SpaceOverview } from '../types/climate';

interface SensorHealthPanelProps {
  spaces: SpaceOverview[];
  isAdmin: boolean;
  onUpdated: () => void;
}

export function SensorHealthPanel({ spaces, isAdmin, onUpdated }: SensorHealthPanelProps) {
  const [sensors, setSensors] = useState<Sensor[]>([]);
  const [sentinelStatus, setSentinelStatus] = useState<SentinelForwarderStatus | null>(null);
  const [selectedSensorId, setSelectedSensorId] = useState<string | null>(null);
  const [calibrations, setCalibrations] = useState<SensorCalibration[]>([]);
  const [offsetStr, setOffsetStr] = useState('0.0');
  const [reason, setReason] = useState('');
  const [saving, setSaving] = useState(false);
  const [togglingSensorId, setTogglingSensorId] = useState<string | null>(null);
  const [statusMsg, setStatusMsg] = useState<string | null>(null);

  const loadSensors = useCallback(async () => {
    try {
      const res = await apiClient.listSensors();
      setSensors(res.items);
      if (isAdmin) {
        apiClient.getSentinelStatus().then(setSentinelStatus).catch(() => setSentinelStatus(null));
      }
    } catch {
      // Errors surfaced by parent banner if needed
    }
  }, [isAdmin]);

  useEffect(() => {
    void loadSensors();
  }, [loadSensors, spaces]);

  useEffect(() => {
    if (!selectedSensorId) {
      setCalibrations([]);
      return;
    }
    let cancelled = false;
    setOffsetStr('0.0');
    setReason('');
    apiClient
      .listCalibrations(selectedSensorId)
      .then((res) => {
        if (!cancelled) setCalibrations(res.items);
      })
      .catch(() => {
        if (!cancelled) setCalibrations([]);
      });
    return () => {
      cancelled = true;
    };
  }, [selectedSensorId]);

  async function handleAssignSpace(sensor: Sensor, spaceId: string) {
    try {
      await apiClient.updateSensor(sensor.id, {
        spaceId: spaceId || null,
        displayName: sensor.displayName,
      });
      setStatusMsg(`Updated assignment for ${sensor.displayName}`);
      await loadSensors();
      onUpdated();
    } catch (err) {
      setStatusMsg(err instanceof Error ? err.message : 'Failed to assign sensor');
    }
  }

  async function handleToggleSentinelForward(sensor: Sensor, enabled: boolean) {
    if (togglingSensorId === sensor.id) return;
    setTogglingSensorId(sensor.id);
    try {
      await apiClient.updateSensorForwarding(sensor.id, {
        sentinelForwardEnabled: enabled,
        sentinelExternalDeviceId: sensor.sentinelExternalDeviceId ?? null,
      });
      setStatusMsg(
        enabled
          ? `Enabled optional Sentinel forwarding for ${sensor.displayName}`
          : `Disabled Sentinel forwarding for ${sensor.displayName}`,
      );
      await loadSensors();
    } catch (err) {
      setStatusMsg(err instanceof Error ? err.message : 'Failed to update Sentinel forwarding');
    } finally {
      setTogglingSensorId(null);
    }
  }

  async function handleAddCalibration(e: FormEvent) {
    e.preventDefault();
    if (!selectedSensorId || saving) return;
    const offset = Number(offsetStr);
    if (Number.isNaN(offset) || offset < -20 || offset > 20) {
      setStatusMsg('Offset must be a number between -20 and +20 °C');
      return;
    }
    setSaving(true);
    try {
      await apiClient.createCalibration(selectedSensorId, {
        metricType: 'temperature',
        offsetValue: offset,
        reason: reason.trim() || 'Manual calibration offset',
      });
      setReason('');
      setStatusMsg('Calibration offset saved (raw values remain preserved).');
      const res = await apiClient.listCalibrations(selectedSensorId);
      setCalibrations(res.items);
      onUpdated();
    } catch (err) {
      setStatusMsg(err instanceof Error ? err.message : 'Failed to save calibration');
    } finally {
      setSaving(false);
    }
  }

  return (
    <section className="card" aria-label="Sensor health and calibration provenance">
      <div className="chart-controls">
        <div>
          <h2 style={{ margin: 0, fontSize: '1.1rem' }}>Sensors &amp; Calibration Provenance</h2>
          <p style={{ margin: '0.15rem 0 0', fontSize: '0.82rem', color: 'var(--text-secondary)' }}>
            Offsets apply to incoming readings while preserving immutable raw values (FR-008, FR-009).
          </p>
        </div>
      </div>

      {isAdmin && sentinelStatus && (
        <div
          className="meta-row"
          style={{
            marginBottom: '0.75rem',
            padding: '0.5rem 0.7rem',
            borderRadius: 'var(--radius-md)',
            background: 'var(--bg-surface-subtle)',
            flexWrap: 'wrap',
          }}
        >
          <span>
            <strong>Persephone&apos;s Sentinel (Optional):</strong>{' '}
            {sentinelStatus.enabled ? `Enabled (${sentinelStatus.sourceSystem})` : 'Disabled (default)'}
          </span>
          {sentinelStatus.enabled && (
            <span>
              Batches: {sentinelStatus.sentBatches} · Accepted: {sentinelStatus.accepted} · Ignored:{' '}
              {sentinelStatus.ignored} · Queued: {sentinelStatus.queuedReadings}
              {sentinelStatus.unknownSensors > 0 ? ` · Unknown: ${sentinelStatus.unknownSensors}` : ''}
              {sentinelStatus.rejected > 0 ? ` · Rejected: ${sentinelStatus.rejected}` : ''}
              {sentinelStatus.droppedReadings > 0 ? ` · Dropped: ${sentinelStatus.droppedReadings}` : ''}
              {sentinelStatus.failedBatches > 0 ? ` · Failed: ${sentinelStatus.failedBatches}` : ''}
              {sentinelStatus.lastError ? ` · Error: ${sentinelStatus.lastError}` : ''}
            </span>
          )}
        </div>
      )}

      {statusMsg && (
        <p className="badge badge-accent" role="status" style={{ marginBottom: '0.75rem' }}>
          {statusMsg}
        </p>
      )}

      {sensors.length === 0 ? (
        <p className="summary-label">No sensors discovered yet.</p>
      ) : (
        <div className="chart-stats-grid" style={{ marginTop: 0 }}>
          {sensors.map((sensor) => (
            <div key={sensor.id} className="stat-tile" style={{ display: 'flex', flexDirection: 'column', gap: '0.5rem' }}>
              <div style={{ display: 'flex', justifyContent: 'space-between', gap: '0.4rem', alignItems: 'center' }}>
                <strong>{sensor.displayName}</strong>
                <span className={`badge ${sensor.availability === 'online' ? 'badge-accent' : 'badge-warn'}`}>
                  {sensor.availability}
                </span>
              </div>
              <div className="meta-row">
                <span>Source: {sensor.sourceSystem}</span>
                {sensor.batteryPercent != null && <span>Battery: {sensor.batteryPercent.toFixed(0)}%</span>}
              </div>
              <div className="meta-row">
                <span>
                  Last contact:{' '}
                  {sensor.lastSeenAtUtc ? new Date(sensor.lastSeenAtUtc).toLocaleTimeString() : 'Never'}
                </span>
              </div>

              {isAdmin && (
                <>
                  <div className="field">
                    <label htmlFor={`assign-${sensor.id}`}>Assigned Space</label>
                    <select
                      id={`assign-${sensor.id}`}
                      value={sensor.spaceId ?? ''}
                      onChange={(e) => void handleAssignSpace(sensor, e.target.value)}
                    >
                      <option value="">Unassigned</option>
                      {spaces.map((sp) => (
                        <option key={sp.id} value={sp.id}>
                          {sp.name} ({sp.zoneType.replace('_', ' ')})
                        </option>
                      ))}
                    </select>
                  </div>
                  <label style={{ display: 'flex', alignItems: 'center', gap: '0.4rem', fontSize: '0.8rem' }}>
                    <input
                      type="checkbox"
                      checked={Boolean(sensor.sentinelForwardEnabled)}
                      disabled={togglingSensorId === sensor.id}
                      onChange={(e) => void handleToggleSentinelForward(sensor, e.target.checked)}
                    />
                    Forward to Persephone&apos;s Sentinel (opt-in)
                  </label>
                </>
              )}

              <button
                type="button"
                className={`btn btn-chip ${selectedSensorId === sensor.id ? 'active' : ''}`}
                aria-pressed={selectedSensorId === sensor.id}
                onClick={() => setSelectedSensorId((cur) => (cur === sensor.id ? null : sensor.id))}
              >
                {selectedSensorId === sensor.id ? 'Hide Calibration' : 'Calibration History'}
              </button>
            </div>
          ))}
        </div>
      )}

      {selectedSensorId && (
        <div style={{ marginTop: '1rem', borderTop: '1px solid var(--border-subtle)', paddingTop: '1rem' }}>
          <h3 style={{ margin: '0 0 0.65rem', fontSize: '0.95rem' }}>Calibration Offset History</h3>
          {isAdmin && (
            <form onSubmit={handleAddCalibration} className="form-inline" style={{ marginBottom: '0.85rem' }}>
              <div className="field" style={{ flex: '0 1 140px' }}>
                <label htmlFor="cal-offset">Temp Offset (°C)</label>
                <input
                  id="cal-offset"
                  type="number"
                  step="0.01"
                  min="-20"
                  max="20"
                  value={offsetStr}
                  onChange={(e) => setOffsetStr(e.target.value)}
                  required
                />
              </div>
              <div className="field" style={{ flex: '1 1 220px' }}>
                <label htmlFor="cal-reason">Reason / Reference</label>
                <input
                  id="cal-reason"
                  placeholder="e.g. Verified against reference thermometer"
                  value={reason}
                  onChange={(e) => setReason(e.target.value)}
                />
              </div>
              <button type="submit" className="btn btn-primary" disabled={saving}>
                {saving ? 'Saving…' : 'Save Offset'}
              </button>
            </form>
          )}
          {calibrations.length === 0 ? (
            <p className="summary-label">No calibration offsets recorded for this sensor (raw = corrected).</p>
          ) : (
            <ul style={{ margin: 0, paddingLeft: '1.1rem', fontSize: '0.85rem' }}>
              {calibrations.map((c) => (
                <li key={c.id}>
                  <strong>
                    {c.offsetValue >= 0 ? '+' : ''}
                    {c.offsetValue.toFixed(2)} °C
                  </strong>{' '}
                  ({c.metricType}) from {new Date(c.validFromUtc).toLocaleString()} — {c.reason}
                </li>
              ))}
            </ul>
          )}
        </div>
      )}
    </section>
  );
}
