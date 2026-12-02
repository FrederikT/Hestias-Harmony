import { useEffect, useState } from 'react';
import { useI18n } from '../i18n/I18nContext';
import { localizeBackendText, localizeProfileName, localizeSpaceName } from '../i18n/localizeBackend';
import type { SpaceOverview } from '../types/climate';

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
  const { lang, t } = useI18n();
  const displayName = localizeSpaceName(space.name, lang);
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
    <article className="card space-card" aria-label={`Climate card for ${displayName}`}>
      <div className="space-card-header">
        <div>
          <h3 className="space-title">{displayName}</h3>
          <div style={{ display: 'flex', gap: '0.35rem', marginTop: '0.35rem', flexWrap: 'wrap' }}>
            <span className={`badge badge-${space.zoneType}`}>{t.zone[space.zoneType]}</span>
            <span className={`badge ${space.status === 'online' ? 'badge-accent' : 'badge-warn'}`}>
              {t.status[space.status] ?? space.status.replace('_', ' ')}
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
          {selectedForChart ? t.inChart : t.compare}
        </button>
      </div>

      {tempReading ? (
        <div className="temp-display">
          <span className="temp-value">
            {tempReading.value.toFixed(1)} {tempReading.unit}
          </span>
          <span className="badge badge-subtle">
            {t.evidence[tempReading.evidenceType] ?? tempReading.evidenceType}
          </span>
          {tempReading.qualityStatus !== 'ok' && (
            <span className="badge badge-err">
              {t.qualityLabel}: {tempReading.qualityStatus.replaceAll('_', ' ')}
            </span>
          )}
          {space.temperatureDeltaVsOutdoorC != null && (
            <span className="badge badge-subtle">
              {t.deltaOutdoor}: {space.temperatureDeltaVsOutdoorC >= 0 ? '+' : ''}
              {space.temperatureDeltaVsOutdoorC.toFixed(1)} °C
            </span>
          )}
        </div>
      ) : (
        <p className="summary-label">{t.noTempYet}</p>
      )}

      {/* Dynamic capability rendering (FR-006): only render metrics actually present */}
      {additionalReadings.length > 0 && (
        <div className="meta-row">
          {additionalReadings.map((r) => (
            <span key={r.metricType} className="badge badge-subtle">
              {t.metric[r.metricType] ?? r.metricType}: {r.value.toFixed(1)} {r.unit} (
              {t.evidence[r.evidenceType] ?? r.evidenceType})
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
                title={localizeBackendText(st.explanation, lang)}
              >
                {t.comfortState[st.state] ?? st.state.replaceAll('_', ' ')}
              </span>
            ))}
          </div>
          <span>
            {localizeProfileName(space.comfort.activeProfileName, lang)} ({space.comfort.targetTempMinC.toFixed(1)}–
            {space.comfort.targetTempMaxC.toFixed(1)} °C)
          </span>
        </div>
      )}

      {/* Deterministic Ventilation Engine Recommendation (FR-020..FR-026) */}
      {space.ventilation && space.ventilation.reasons.length > 0 ? (
        <div className="advisory-box">
          <div className="meta-row" style={{ marginBottom: '0.25rem' }}>
            <strong>
              {t.ventAction[space.ventilation.action] ?? t.ventAction.no_action}
            </strong>
            <span className="badge badge-subtle">
              {t.evidence[space.ventilation.evidenceType] ?? space.ventilation.evidenceType}
            </span>
          </div>
          {space.ventilation.reasons.map((reason, idx) => (
            <div key={idx} style={{ marginTop: idx > 0 ? '0.25rem' : 0 }}>
              {localizeBackendText(reason, lang)}
            </div>
          ))}
          {space.ventilation.conflicts &&
            space.ventilation.conflicts.map((conflict, idx) => (
              <div key={idx} style={{ marginTop: '0.35rem', fontSize: '0.8rem', color: 'var(--status-warn)' }}>
                {localizeBackendText(conflict, lang)}
              </div>
            ))}
        </div>
      ) : (
        space.advisorySummary && (
          <div className="advisory-box">
            <div className="meta-row" style={{ marginBottom: '0.25rem' }}>
              <strong>{t.advisory}</strong>
              {space.advisoryEvidenceType && (
                <span className="badge badge-subtle">
                  {t.evidence[space.advisoryEvidenceType] ?? space.advisoryEvidenceType}
                </span>
              )}
            </div>
            {localizeBackendText(space.advisorySummary, lang)}
          </div>
        )
      )}

      {/* Manual Ventilation Session Timer (FR-027, FR-029, UC-03) */}
      {space.zoneType === 'indoor' && canManageSessions && (
        <div className="meta-row">
          {space.activeSession ? (
            <span className="badge badge-warn">
              {t.ventilating} · {formatDuration(elapsedSec)}
            </span>
          ) : (
            <span>{t.noActiveSession}</span>
          )}
          <button
            type="button"
            className={`btn btn-chip ${space.activeSession ? 'btn-danger' : 'btn-primary'}`}
            disabled={sessionBusy}
            onClick={() => void handleSessionAction()}
          >
            {sessionBusy
              ? t.updating
              : space.activeSession
                ? t.stopSession
                : t.startVentilation}
          </button>
        </div>
      )}

      <div className="meta-row">
        <span>
          {tempReading
            ? t.updatedAt(new Date(tempReading.observedAtUtc).toLocaleTimeString(t.locale))
            : t.awaitingSensorData}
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
                  {deleting ? t.removing : t.confirmRemove}
                </button>
                <button
                  type="button"
                  className="btn btn-chip"
                  disabled={deleting}
                  onClick={() => setConfirmingDelete(false)}
                >
                  {t.cancel}
                </button>
              </>
            ) : (
              <button
                type="button"
                className="btn btn-chip"
                onClick={() => setConfirmingDelete(true)}
                aria-label={`${t.remove} ${space.name}`}
              >
                {t.remove}
              </button>
            )}
          </div>
        )}
      </div>
    </article>
  );
}
