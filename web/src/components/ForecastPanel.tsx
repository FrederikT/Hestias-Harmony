import { useEffect, useState } from 'react';
import { apiClient } from '../api/client';
import { useI18n } from '../i18n/I18nContext';
import {
  localizeBackendText,
  localizeSpaceName,
  localizeTrend,
  localizeWeatherProvider,
  localizeWeatherStatus,
} from '../i18n/localizeBackend';
import type { SpaceAnalytics, SpaceOverview, WeatherForecastSnapshot } from '../types/climate';

interface ForecastPanelProps {
  spaces: SpaceOverview[];
}

export function ForecastPanel({ spaces }: ForecastPanelProps) {
  const { lang, t } = useI18n();
  const indoorSpaces = spaces.filter((s) => s.zoneType === 'indoor');
  const [selectedSpaceId, setSelectedSpaceId] = useState(indoorSpaces[0]?.id ?? '');
  const [weather, setWeather] = useState<WeatherForecastSnapshot | null>(null);
  const [analytics, setAnalytics] = useState<SpaceAnalytics | null>(null);

  useEffect(() => {
    if (indoorSpaces.length === 0) {
      setSelectedSpaceId('');
    } else if (!indoorSpaces.some((s) => s.id === selectedSpaceId)) {
      setSelectedSpaceId(indoorSpaces[0].id);
    }
  }, [selectedSpaceId, indoorSpaces]);

  useEffect(() => {
    let cancelled = false;
    apiClient
      .getWeather()
      .then((w) => {
        if (!cancelled) setWeather(w);
      })
      .catch(() => {});
    return () => {
      cancelled = true;
    };
  }, []);

  useEffect(() => {
    if (!selectedSpaceId) {
      setAnalytics(null);
      return;
    }
    let cancelled = false;
    apiClient
      .getSpaceAnalytics(selectedSpaceId)
      .then((a) => {
        if (!cancelled) setAnalytics(a);
      })
      .catch(() => {
        if (!cancelled) setAnalytics(null);
      });
    return () => {
      cancelled = true;
    };
  }, [selectedSpaceId]);

  return (
    <section className="card" aria-label={t.forecastTitle}>
      <div className="chart-controls">
        <div>
          <h2 style={{ margin: 0, fontSize: '1.1rem' }}>{t.forecastTitle}</h2>
          <p style={{ margin: '0.15rem 0 0', fontSize: '0.82rem', color: 'var(--text-secondary)' }}>
            {t.forecastSubtitle}
          </p>
        </div>
        <div style={{ display: 'flex', gap: '0.5rem', alignItems: 'center', flexWrap: 'wrap' }}>
          {weather && (
            <span className={`badge ${weather.status === 'ok' ? 'badge-accent' : 'badge-warn'}`}>
              {t.weatherLabel} ({localizeWeatherProvider(weather.provider, lang)}):{' '}
              {localizeWeatherStatus(weather.status, lang)}
              {weather.currentTempC != null ? ` · ${weather.currentTempC.toFixed(1)} °C` : ''}
            </span>
          )}
          {indoorSpaces.length > 0 && (
            <select
              aria-label={t.forecastTitle}
              value={selectedSpaceId}
              onChange={(e) => setSelectedSpaceId(e.target.value)}
            >
              {indoorSpaces.map((sp) => (
                <option key={sp.id} value={sp.id}>
                  {localizeSpaceName(sp.name, lang)}
                </option>
              ))}
            </select>
          )}
        </div>
      </div>

      {weather?.statusMessage && (
        <p style={{ margin: '0 0 0.75rem', fontSize: '0.82rem', color: 'var(--text-secondary)' }}>
          {localizeBackendText(weather.statusMessage, lang)}
        </p>
      )}

      {analytics && (
        <div style={{ display: 'flex', flexDirection: 'column', gap: '0.85rem' }}>
          <div className="meta-row">
            <span>
              {t.trendLabel}: <strong>{localizeTrend(analytics.trendDirection, lang)}</strong>
              {analytics.changeRateCPerHour != null &&
                ` (${analytics.changeRateCPerHour >= 0 ? '+' : ''}${analytics.changeRateCPerHour.toFixed(2)} °C/h)`}
            </span>
            <span className={`badge ${analytics.lowDataBasis ? 'badge-warn' : 'badge-subtle'}`}>
              {localizeBackendText(analytics.dataBasisNote, lang)}
            </span>
          </div>

          {(analytics.optimalWindows ?? []).length > 0 && (
            <div className="advisory-box">
              <div className="meta-row" style={{ marginBottom: '0.25rem' }}>
                <strong>{t.upcomingCoolingWindows}</strong>
                <span className="badge badge-subtle">{t.evidence.forecast}</span>
              </div>
              {(analytics.optimalWindows ?? []).map((w, idx) => (
                <div key={idx} style={{ marginTop: idx > 0 ? '0.3rem' : 0 }}>
                  {new Date(w.startUtc).toLocaleTimeString(t.locale, { hour: '2-digit', minute: '2-digit' })}–
                  {new Date(w.endUtc).toLocaleTimeString(t.locale, { hour: '2-digit', minute: '2-digit' })}:{' '}
                  {t.outdoorForecastCooler(w.expectedDeltaC.toFixed(1))}{' '}
                  <span style={{ fontSize: '0.78rem', color: 'var(--text-secondary)' }}>({w.uncertainty})</span>
                </div>
              ))}
            </div>
          )}

          {analytics.forecast.length > 0 && (
            <div className="chart-stats-grid" style={{ marginTop: 0 }}>
              {analytics.forecast.slice(0, 6).map((pt) => (
                <div key={pt.timeUtc} className="stat-tile">
                  <div className="meta-row">
                    <strong>{new Date(pt.timeUtc).toLocaleTimeString(t.locale, { hour: '2-digit', minute: '2-digit' })}</strong>
                    <span className="badge badge-subtle">
                      {t.evidence[pt.evidenceType] ?? pt.evidenceType}
                    </span>
                  </div>
                  <div style={{ fontSize: '1.15rem', fontWeight: 700, marginTop: '0.25rem' }}>
                    {pt.predictedTempC.toFixed(1)} °C{' '}
                    <span style={{ fontSize: '0.8rem', fontWeight: 400, color: 'var(--text-secondary)' }}>
                      ±{pt.uncertaintyC.toFixed(1)}°
                    </span>
                  </div>
                  {pt.outdoorTempC != null && (
                    <div style={{ fontSize: '0.78rem', color: 'var(--text-secondary)' }}>
                      {t.outdoorForecastTemp(pt.outdoorTempC.toFixed(1))}
                    </div>
                  )}
                </div>
              ))}
            </div>
          )}

          {analytics.estimatedSessions.length > 0 && (
            <div className="stat-tile">
              <div className="meta-row" style={{ marginBottom: '0.25rem' }}>
                <strong>{t.estimatedVentPhases}</strong>
                <span className="badge badge-warn">{t.estimatedNotVerified}</span>
              </div>
              {analytics.estimatedSessions.map((ev, i) => (
                <div key={i} style={{ fontSize: '0.84rem' }}>
                  {new Date(ev.startedAtUtc).toLocaleTimeString(t.locale)}–{new Date(ev.endedAtUtc).toLocaleTimeString(t.locale)}: −
                  {ev.tempDropC.toFixed(1)} °C ({t.confidence(ev.confidencePct)}) — {ev.disclaimer}
                </div>
              ))}
            </div>
          )}

          {analytics.anomalies.length > 0 && (
            <div className="stat-tile">
              <strong>{t.detectedAnomalies(analytics.anomalies.length)}</strong>
              {analytics.anomalies.slice(-3).map((a, i) => (
                <div key={i} style={{ fontSize: '0.84rem', marginTop: '0.2rem' }}>
                  {new Date(a.observedAtUtc).toLocaleString(t.locale)}: {a.reason}
                </div>
              ))}
            </div>
          )}
        </div>
      )}
    </section>
  );
}
