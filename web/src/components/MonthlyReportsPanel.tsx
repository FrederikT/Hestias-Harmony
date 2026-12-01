import { useCallback, useEffect, useState } from 'react';
import { apiClient } from '../api/client';
import type { MonthlyReport } from '../types/climate';

interface MonthlyReportsPanelProps {
  isAdmin: boolean;
}

export function MonthlyReportsPanel({ isAdmin }: MonthlyReportsPanelProps) {
  const [reports, setReports] = useState<MonthlyReport[]>([]);
  const [generating, setGenerating] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const load = useCallback(async () => {
    try {
      const res = await apiClient.listMonthlyReports();
      setReports(res.items);
    } catch {
      // Non-fatal
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  async function handleGenerate() {
    if (generating) return;
    setGenerating(true);
    setError(null);
    try {
      await apiClient.generateMonthlyReport();
      await load();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to generate monthly report');
    } finally {
      setGenerating(false);
    }
  }

  return (
    <section className="card" aria-label="Automated monthly climate reports">
      <div className="chart-controls" style={{ marginBottom: '0.75rem' }}>
        <div>
          <h2 style={{ margin: 0, fontSize: '1.1rem' }}>Monthly Climate Reports</h2>
          <p style={{ margin: '0.15rem 0 0', fontSize: '0.82rem', color: 'var(--text-secondary)' }}>
            Automatically generated after each completed calendar month; missing sensors are explicitly noted (FR-046, FR-047).
          </p>
        </div>
        {isAdmin && (
          <button
            type="button"
            className="btn btn-chip"
            disabled={generating}
            onClick={() => void handleGenerate()}
          >
            {generating ? 'Generating…' : 'Generate Previous Month'}
          </button>
        )}
      </div>

      {error && (
        <div className="error-banner" role="alert" style={{ marginBottom: '0.75rem' }}>
          <span>{error}</span>
          <button type="button" className="btn btn-chip" onClick={() => setError(null)}>
            Dismiss
          </button>
        </div>
      )}

      {reports.length === 0 ? (
        <p className="summary-label">No completed monthly reports generated yet.</p>
      ) : (
        <div style={{ display: 'flex', flexDirection: 'column', gap: '0.85rem' }}>
          {reports.slice(0, 6).map((rep) => (
            <div key={rep.id} className="stat-tile">
              <div className="meta-row" style={{ marginBottom: '0.35rem' }}>
                <strong style={{ color: 'var(--text-primary)', fontSize: '0.95rem' }}>
                  {rep.year}-{String(rep.month).padStart(2, '0')} ({rep.timezone})
                </strong>
                <div style={{ display: 'flex', gap: '0.35rem', flexWrap: 'wrap' }}>
                  <span className="badge badge-subtle">{rep.payload.evidenceType}</span>
                  <span className="badge badge-indoor">
                    Indoor avg:{' '}
                    {rep.payload.indoorAverageTempC != null
                      ? `${rep.payload.indoorAverageTempC.toFixed(1)} °C`
                      : 'unavailable'}
                  </span>
                  {rep.payload.prevMonthIndoorAvgDeltaC != null && (
                    <span className="badge badge-subtle">
                      vs prev month: {rep.payload.prevMonthIndoorAvgDeltaC >= 0 ? '+' : ''}
                      {rep.payload.prevMonthIndoorAvgDeltaC.toFixed(1)} °C
                    </span>
                  )}
                  <span className="badge badge-subtle">
                    Sessions: {rep.payload.totalVentilationSessions}
                  </span>
                </div>
              </div>
              <div className="meta-row" style={{ gap: '0.6rem' }}>
                {rep.payload.spaces.map((sp) => (
                  <span key={sp.spaceId}>
                    <span className={`badge badge-${sp.zoneType}`} style={{ marginRight: '0.3rem' }}>
                      {sp.zoneType.replaceAll('_', ' ')}
                    </span>
                    <strong>{sp.spaceName}</strong>:{' '}
                    {sp.timeWeightedAvgC != null
                      ? `${sp.timeWeightedAvgC.toFixed(1)} °C (${sp.minTempC?.toFixed(1)}–${sp.maxTempC?.toFixed(1)} °C)`
                      : 'no data'}
                    {sp.dataIncomplete ? ' · incomplete' : ''}
                    {sp.missingMetrics.length > 0 ? ` · unavailable: ${sp.missingMetrics.join(', ')}` : ''}
                  </span>
                ))}
              </div>
              {rep.payload.notes.length > 0 && (
                <div style={{ marginTop: '0.35rem', fontSize: '0.78rem', color: 'var(--text-secondary)' }}>
                  {rep.payload.notes.join(' ')}
                </div>
              )}
            </div>
          ))}
        </div>
      )}
    </section>
  );
}
