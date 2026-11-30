import { useState } from 'react';
import type { SpaceOverview, ZoneType } from '../types/climate';

interface SpaceCardProps {
  space: SpaceOverview;
  selectedForChart: boolean;
  onToggleChart: (spaceId: string) => void;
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
  canDelete,
  onDelete,
}: SpaceCardProps) {
  const [confirmingDelete, setConfirmingDelete] = useState(false);
  const [deleting, setDeleting] = useState(false);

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
              Quality: {tempReading.qualityStatus.replace('_', ' ')}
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

      {space.advisorySummary && (
        <div className="advisory-box">
          <div className="meta-row" style={{ marginBottom: '0.25rem' }}>
            <strong>Advisory</strong>
            {space.advisoryEvidenceType && (
              <span className="badge badge-subtle">{space.advisoryEvidenceType}</span>
            )}
          </div>
          {space.advisorySummary}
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
