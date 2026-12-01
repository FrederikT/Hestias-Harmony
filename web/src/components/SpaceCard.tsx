import { useEffect, useState } from 'react';
import type { SpaceOverview, ZoneType } from '../types/climate';

interface SpaceCardProps {
  space: SpaceOverview;
  selectedForChart: boolean;
  onToggleChart: (spaceId: string) => void;
  canManageSessions?: boolean;
  onStartSession?: (spaceId: string, goal: string) => Promise<void> | void;
  onStopSession?: (sessionId: string) => Promise<void> | void;
  canDelete?: boolean;
  onDelete?: (spaceId: string) => Promise<void> | void;
}

const ZONE_LABELS: Record<ZoneType, string> = {
  indoor: 'Indoor',
  sheltered_outdoor: 'Sheltered Outdoor',
  outdoor: 'Outdoor',
};

const METRIC_LABELS: Record<string, string> = {
  temperature: 'Temperature',
  relative_humidity: 'Relative Humidity',
  co2: 'CO₂',
  air_quality: 'Air Quality',
};

export function SpaceCard({
  space,
  selectedForChart,
  onToggleChart,
  canManageSessions,
  onStartSession,
  onStopSession,
  canDelete,
  onDelete,
}: SpaceCardProps) {
  const [confirmingDelete, setConfirmingDelete] = useState(false);
  const [deleting, setDeleting] = useState(false);
  const [sessionBusy, setSessionBusy] = useState(false);
  const [elapsedSec, setElapsedSec] = useState(0);

  useEffect(() => {
    if (!space.activeSession || space.activeSession.endedAtUtc) {
      setElapsedSec(0);
      return;
    }
    const startMs = new Date(space.activeSession.startedAtUtc).getTime();
    const update = () => setElapsedSec(Math.max(0, Math.floor((Date.now() - startMs) / 1000)));
    update();
    const id = window.setInterval(update, 1000);
    return () => window.clearInterval(id);
  }, [space.activeSession]);

  const formatDuration = (sec: number) => {
    const m = Math.floor(sec / 60);
    const s = sec % 60;
    return `${String(m).padStart(2, '0')}:${String(s).padStart(2, '0')}`;
  };

  async function handleSessionAction() {
    setSessionBusy(true);
    try {
      if (space.activeSession && onStopSession) {
        await onStopSession(space.activeSession.id);
      } else if (onStartSession) {
        const goal = space.ventilation?.goals?.[0] ?? 'air_exchange';
        await onStartSession(space.id, goal);
      }
    } finally {
      setSessionBusy(false);
    }
  }

  const tempReading = space.latestReadings.find((r) => r.metricType === 'temperature');
  const additionalReadings = space.latestReadings.filter((r) => r.metricType !== 'temperature');

  async function handleConfirmDelete() {
    if (!onDelete) return;
    setDeleting(true);
    try {
      await onDelete(space.id);
    } finally {
      setDeleting(false);
      setConfirmingDelete(false);
    }
  }

  return (
    <article className="card space-card" aria-label={`Climate card for ${space.name}`}>
      <div className="space-card-header">
        <div>
          <h3 className="space-title">{space.name}</h3>
          <div style={{ display: 'flex', gap: '0.35rem', marginTop: '0.35rem', flexWrap: 'wrap' }}>
            <span className={`badge badge-${space.zoneType}`}>{ZONE_LABELS[space.zoneType]}</span>
            <span className={`badge ${space.status === 'online' ? 'badge-accent' : 'badge-warn'}`}>
              {space.status === 'online' ? 'Live' : space.status.replace('_', ' ')}
            </span>
          </div>
        </div>
        <button
          type="button"
          className={`btn btn-chip ${selectedForChart ? 'active' : ''}`}
          onClick={() => onToggleChart(space.id)}
          aria-pressed={selectedForChart}
          aria-label={
            selectedForChart ? `Remove ${space.name} from chart` : `Compare ${space.name} in chart`
          }
        >
          {selectedForChart ? 'In chart' : '+ Compare'}
        </button>
      </div>

      {tempReading ? (
        <div className="temp-display">
          <span className="temp-value">
            {tempReading.value.toFixed(1)} {tempReading.unit}
          </span>
          <span className="badge badge-subtle">{tempReading.evidenceType}</span>
          {tempReading.qualityStatus !== 'ok' && (
            <span className="badge badge-err">
              Quality: {tempReading.qualityStatus.replaceAll('_', ' ')}
            </span>
          )}
          {space.temperatureDeltaVsOutdoorC != null && (
            <span className="badge badge-subtle">
              Δ Outdoor: {space.temperatureDeltaVsOutdoorC >= 0 ? '+' : ''}
              {space.temperatureDeltaVsOutdoorC.toFixed(1)} °C
            </span>
          )}
        </div>
      ) : (
        <p className="summary-label">No temperature reading available yet</p>
      )}

      {/* Dynamic capability rendering (FR-006): only render metrics actually present */}
      {additionalReadings.length > 0 && (
        <div className="meta-row">
          {additionalReadings.map((r) => (
            <span key={r.metricType} className="badge badge-subtle">
              {METRIC_LABELS[r.metricType] ?? r.metricType}: {r.value.toFixed(1)} {r.unit} ({r.evidenceType})
              {r.qualityStatus !== 'ok' ? ` · ${r.qualityStatus.replace('_', ' ')}` : ''}
            </span>
          ))}
        </div>
      )}

      {/* Multi-state comfort evaluation (FR-018, UC-02) */}
      {space.comfort && (
        <div className="meta-row" aria-label="Comfort evaluation">
          <div style={{ display: 'flex', gap: '0.35rem', flexWrap: 'wrap' }}>
            {space.comfort.subStates.map((st) => (
              <span
                key={st.metricType}
                className={`badge ${st.state === 'optimal' ? 'badge-accent' : 'badge-warn'}`}
                title={st.explanation}
              >
                {st.state.replaceAll('_', ' ')}
              </span>
            ))}
          </div>
          <span>
            {space.comfort.activeProfileName} ({space.comfort.targetTempMinC.toFixed(1)}–
            {space.comfort.targetTempMaxC.toFixed(1)} °C)
          </span>
        </div>
      )}

      {/* Deterministic Ventilation Engine Recommendation (FR-020..FR-026) */}
      {space.ventilation && space.ventilation.reasons.length > 0 ? (
        <div className="advisory-box">
          <div className="meta-row" style={{ marginBottom: '0.25rem' }}>
            <strong>
              {space.ventilation.action === 'ventilate_now'
                ? 'Ventilate Now'
                : space.ventilation.action === 'stop_ventilation'
                  ? 'Stop Ventilation'
                  : space.ventilation.action === 'avoid_ventilation'
                    ? 'Avoid Ventilation'
                    : 'Climate Status'}
            </strong>
            <span className="badge badge-subtle">{space.ventilation.evidenceType}</span>
          </div>
          {space.ventilation.reasons.map((reason, idx) => (
            <div key={idx} style={{ marginTop: idx > 0 ? '0.25rem' : 0 }}>
              {reason}
            </div>
          ))}
          {space.ventilation.conflicts &&
            space.ventilation.conflicts.map((conflict, idx) => (
              <div key={idx} style={{ marginTop: '0.35rem', fontSize: '0.8rem', color: 'var(--status-warn)' }}>
                {conflict}
              </div>
            ))}
        </div>
      ) : (
        space.advisorySummary && (
          <div className="advisory-box">
            <div className="meta-row" style={{ marginBottom: '0.25rem' }}>
              <strong>Advisory</strong>
              {space.advisoryEvidenceType && (
                <span className="badge badge-subtle">{space.advisoryEvidenceType}</span>
              )}
            </div>
            {space.advisorySummary}
          </div>
        )
      )}

      {/* Manual Ventilation Session Timer (FR-027, FR-029, UC-03) */}
      {space.zoneType === 'indoor' && canManageSessions && (
        <div className="meta-row">
          {space.activeSession ? (
            <span className="badge badge-warn">
              Ventilating · {formatDuration(elapsedSec)}
            </span>
          ) : (
            <span>No active ventilation session</span>
          )}
          <button
            type="button"
            className={`btn btn-chip ${space.activeSession ? 'btn-danger' : 'btn-primary'}`}
            disabled={sessionBusy}
            onClick={() => void handleSessionAction()}
          >
            {sessionBusy
              ? 'Updating…'
              : space.activeSession
                ? 'Stop Session'
                : 'Start Ventilation'}
          </button>
        </div>
      )}

      <div className="meta-row">
        <span>
          {tempReading
            ? `Updated ${new Date(tempReading.observedAtUtc).toLocaleTimeString()}`
            : 'Awaiting sensor data'}
        </span>
        {canDelete && onDelete && (
          <div style={{ display: 'flex', gap: '0.35rem' }}>
            {confirmingDelete ? (
              <>
                <button
                  type="button"
                  className="btn btn-chip btn-danger"
                  disabled={deleting}
                  onClick={() => void handleConfirmDelete()}
                >
                  {deleting ? 'Removing…' : 'Confirm remove'}
                </button>
                <button
                  type="button"
                  className="btn btn-chip"
                  disabled={deleting}
                  onClick={() => setConfirmingDelete(false)}
                >
                  Cancel
                </button>
              </>
            ) : (
              <button
                type="button"
                className="btn btn-chip"
                onClick={() => setConfirmingDelete(true)}
                aria-label={`Remove ${space.name}`}
              >
                Remove
              </button>
            )}
          </div>
        )}
      </div>
    </article>
  );
}
