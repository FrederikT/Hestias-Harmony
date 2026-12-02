import { useI18n } from '../i18n/I18nContext';
import { localizeSpaceName } from '../i18n/localizeBackend';
import type { HistoryResponse } from '../types/climate';

interface TemperatureChartProps {
  history: HistoryResponse | null;
  loading: boolean;
}

const SERIES_VARS = [
  'var(--series-1)',
  'var(--series-2)',
  'var(--series-3)',
  'var(--series-4)',
  'var(--series-5)',
];

// Non-color stroke differentiators (WCAG 1.4.1)
const SERIES_DASHES = [undefined, '10 4', '3 3', '8 3 2 3', '14 4'];

export function TemperatureChart({ history, loading }: TemperatureChartProps) {
  const { lang, t } = useI18n();
  if (loading && !history) {
    return <p className="summary-label">{t.loadingHistory}</p>;
  }
  if (!history || history.series.length === 0) {
    return <p className="summary-label">{t.selectSpaceForChart}</p>;
  }

  // Filter out non-ok quality points from the plotted line & Y scale (matches backend stats).
  const plottedSeries = history.series.map((s) => ({
    ...s,
    validPoints: s.points.filter((p) => p.qualityStatus === 'ok'),
  }));

  const allPoints = plottedSeries.flatMap((s) => s.validPoints);
  if (allPoints.length === 0) {
    return <p className="summary-label">{t.noValidObservations}</p>;
  }

  const width = 820;
  const height = 280;
  const padLeft = 54;
  const padRight = 20;
  const padTop = 18;
  const padBottom = 34;

  const minTime = new Date(history.fromUtc).getTime();
  const maxTime = new Date(history.toUtc).getTime();
  const timeSpan = Math.max(1, maxTime - minTime);

  const values = allPoints.map((p) => p.value);
  const rawMin = Math.min(...values);
  const rawMax = Math.max(...values);
  const minY = Math.floor(rawMin - 1);
  const maxY = Math.ceil(rawMax + 1);
  const ySpan = Math.max(1, maxY - minY);

  const xScale = (iso: string) => {
    const t = new Date(iso).getTime();
    return padLeft + ((t - minTime) / timeSpan) * (width - padLeft - padRight);
  };
  const yScale = (val: number) => {
    return height - padBottom - ((val - minY) / ySpan) * (height - padTop - padBottom);
  };

  const yTicks = 4;
  const gridLines = Array.from({ length: yTicks + 1 }, (_, i) => {
    const val = minY + (ySpan / yTicks) * i;
    return { val, y: yScale(val) };
  });

  const formatTimeTick = (ms: number) => {
    const d = new Date(ms);
    return d.toLocaleString(t.locale, {
      month: 'short',
      day: 'numeric',
      hour: '2-digit',
      minute: '2-digit',
    });
  };

  const seriesNames = plottedSeries.map((s) => s.spaceName).join(', ');

  return (
    <div aria-busy={loading}>
      {loading && (
        <p className="summary-label" style={{ margin: '0 0 0.5rem' }}>
          {t.updatingChart}
        </p>
      )}
      <div className="chart-scroll">
        <svg
          viewBox={`0 0 ${width} ${height}`}
          role="img"
          aria-labelledby="temp-chart-title"
          aria-describedby="temp-chart-stats"
          className="chart-svg"
        >
          <title id="temp-chart-title">Temperature history comparison for {seriesNames}</title>
          {gridLines.map((g, idx) => (
            <g key={idx}>
              <line
                x1={padLeft}
                y1={g.y}
                x2={width - padRight}
                y2={g.y}
                stroke="var(--border-subtle)"
                strokeDasharray="3 3"
              />
              <text
                x={padLeft - 8}
                y={g.y + 4}
                textAnchor="end"
                fontSize="12"
                fill="var(--text-secondary)"
              >
                {g.val.toFixed(1)}°
              </text>
            </g>
          ))}

          <text x={padLeft} y={height - 8} fontSize="12" fill="var(--text-secondary)">
            {formatTimeTick(minTime)}
          </text>
          <text
            x={(padLeft + width - padRight) / 2}
            y={height - 8}
            textAnchor="middle"
            fontSize="12"
            fill="var(--text-secondary)"
          >
            {formatTimeTick(minTime + timeSpan / 2)}
          </text>
          <text
            x={width - padRight}
            y={height - 8}
            textAnchor="end"
            fontSize="12"
            fill="var(--text-secondary)"
          >
            {formatTimeTick(maxTime)}
          </text>

          {plottedSeries.map((s, idx) => {
            const color = SERIES_VARS[idx % SERIES_VARS.length];
            const dash = s.zoneType === 'outdoor' ? '6 4' : SERIES_DASHES[idx % SERIES_DASHES.length];
            if (s.validPoints.length === 1) {
              const p = s.validPoints[0];
              return (
                <circle
                  key={s.spaceId}
                  cx={xScale(p.observedAtUtc)}
                  cy={yScale(p.value)}
                  r={4.5}
                  fill={color}
                />
              );
            }
            if (s.validPoints.length === 0) {
              return null;
            }
            const pathData = s.validPoints
              .map((p, i) => `${i === 0 ? 'M' : 'L'} ${xScale(p.observedAtUtc).toFixed(1)} ${yScale(p.value).toFixed(1)}`)
              .join(' ');
            return (
              <path
                key={s.spaceId}
                d={pathData}
                fill="none"
                stroke={color}
                strokeWidth={s.zoneType === 'outdoor' ? 2.2 : 2.6}
                strokeDasharray={dash}
                strokeLinejoin="round"
                strokeLinecap="round"
              />
            );
          })}
        </svg>
      </div>

      <div id="temp-chart-stats" className="chart-stats-grid">
        {plottedSeries.map((s, idx) => {
          const color = SERIES_VARS[idx % SERIES_VARS.length];
          const dash = s.zoneType === 'outdoor' ? '6 4' : SERIES_DASHES[idx % SERIES_DASHES.length];
          return (
            <div key={s.spaceId} className="stat-tile">
              <div style={{ display: 'flex', alignItems: 'center', gap: '0.45rem', fontWeight: 700, flexWrap: 'wrap' }}>
                <svg width="22" height="10" aria-hidden="true">
                  <line
                    x1="1"
                    y1="5"
                    x2="21"
                    y2="5"
                    stroke={color}
                    strokeWidth="2.5"
                    strokeDasharray={dash}
                  />
                </svg>
                <span>{localizeSpaceName(s.spaceName, lang)}</span>
                {s.stats.dataIncomplete && <span className="badge badge-warn">{t.incomplete}</span>}
              </div>
              <div className="meta-row" style={{ marginTop: '0.35rem' }}>
                <span>
                  {t.timeWeightedAvg}:{' '}
                  <strong>
                    {s.stats.timeWeightedAvg != null ? `${s.stats.timeWeightedAvg.toFixed(1)} ${s.unit}` : '—'}
                  </strong>
                </span>
                <span>
                  {t.minMax}:{' '}
                  {s.stats.min != null && s.stats.max != null
                    ? `${s.stats.min.toFixed(1)} / ${s.stats.max.toFixed(1)} ${s.unit}`
                    : '—'}
                </span>
              </div>
            </div>
          );
        })}
      </div>
    </div>
  );
}
