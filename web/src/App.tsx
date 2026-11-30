import { FormEvent, useCallback, useEffect, useRef, useState } from 'react';
import { apiClient, setStoredKioskToken } from './api/client';
import { LoginView } from './components/LoginView';
import { SpaceCard } from './components/SpaceCard';
import { TemperatureChart } from './components/TemperatureChart';
import type { HistoryResponse, HouseOverview, Principal, ZoneType } from './types/climate';

type ThemeMode = 'light' | 'dark';
type HistoryRange = '24h' | '7d' | '30d';

export function App() {
  const [theme, setTheme] = useState<ThemeMode>(() => {
    const saved = window.localStorage.getItem('hestia_theme');
    if (saved === 'light' || saved === 'dark') return saved;
    return window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light';
  });
  const [kioskMode, setKioskMode] = useState(false);
  const [principal, setPrincipal] = useState<Principal | null>(null);
  const [authChecked, setAuthChecked] = useState(false);

  const [overview, setOverview] = useState<HouseOverview | null>(null);
  const [overviewLoading, setOverviewLoading] = useState(false);
  const [selectedSpaceIds, setSelectedSpaceIds] = useState<string[]>([]);
  const [range, setRange] = useState<HistoryRange>('24h');
  const [history, setHistory] = useState<HistoryResponse | null>(null);
  const [historyLoading, setHistoryLoading] = useState(false);
  const [liveConnected, setLiveConnected] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const [newSpaceName, setNewSpaceName] = useState('');
  const [newSpaceZone, setNewSpaceZone] = useState<ZoneType>('indoor');
  const [creatingSpace, setCreatingSpace] = useState(false);

  const debounceRef = useRef<number | null>(null);

  useEffect(() => {
    document.documentElement.setAttribute('data-theme', theme);
    window.localStorage.setItem('hestia_theme', theme);
  }, [theme]);

  useEffect(() => {
    apiClient
      .getMe()
      .then((p) => {
        setPrincipal(p);
        if (p.type === 'kiosk') {
          setKioskMode(true);
        }
      })
      .catch(() => setPrincipal(null))
      .finally(() => setAuthChecked(true));
  }, []);

  const loadOverview = useCallback(async () => {
    setOverviewLoading(true);
    try {
      const data = await apiClient.getOverview();
      setOverview(data);
      setError(null);
      setSelectedSpaceIds((prev) => {
        if (prev.length > 0) return prev;
        const indoor = data.spaces.find((s) => s.zoneType === 'indoor');
        const outdoor = data.spaces.find((s) => s.zoneType === 'outdoor');
        return [indoor?.id, outdoor?.id].filter((id): id is string => Boolean(id));
      });
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to load climate overview');
    } finally {
      setOverviewLoading(false);
    }
  }, []);

  const loadHistory = useCallback(async () => {
    if (selectedSpaceIds.length === 0) {
      setHistory(null);
      return;
    }
    setHistoryLoading(true);
    try {
      const data = await apiClient.getHistory(selectedSpaceIds, range);
      setHistory(data);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to load history');
    } finally {
      setHistoryLoading(false);
    }
  }, [selectedSpaceIds, range]);

  useEffect(() => {
    if (!principal) return;
    void loadOverview();

    let eventSource: EventSource | null = null;
    if (principal.type === 'user' && typeof EventSource !== 'undefined') {
      eventSource = new EventSource('/api/v1/events/stream', { withCredentials: true });
      eventSource.onopen = () => setLiveConnected(true);
      eventSource.addEventListener('update', () => {
        if (debounceRef.current !== null) {
          window.clearTimeout(debounceRef.current);
        }
        debounceRef.current = window.setTimeout(() => {
          void loadOverview();
        }, 500);
      });
      eventSource.onerror = () => setLiveConnected(false);
    }

    const pollId = window.setInterval(() => {
      void loadOverview();
    }, 30000);

    return () => {
      eventSource?.close();
      if (debounceRef.current !== null) {
        window.clearTimeout(debounceRef.current);
      }
      window.clearInterval(pollId);
    };
  }, [principal, loadOverview]);

  useEffect(() => {
    if (!principal) return;
    void loadHistory();
  }, [principal, loadHistory]);

  async function handleSignOut() {
    try {
      if (principal?.type === 'user') {
        await apiClient.logout();
      }
    } finally {
      setStoredKioskToken('');
      setPrincipal(null);
      setOverview(null);
      setHistory(null);
      setSelectedSpaceIds([]);
      setKioskMode(false);
      setLiveConnected(false);
      setError(null);
    }
  }

  async function handleCreateSpace(e: FormEvent) {
    e.preventDefault();
    if (!newSpaceName.trim() || creatingSpace) return;
    setCreatingSpace(true);
    try {
      const outdoorRef =
        newSpaceZone === 'indoor'
          ? overview?.spaces.find((s) => s.zoneType === 'outdoor')?.id ?? null
          : null;
      await apiClient.createSpace({
        name: newSpaceName.trim(),
        zoneType: newSpaceZone,
        outdoorReferenceSpaceId: outdoorRef,
      });
      setNewSpaceName('');
      await loadOverview();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to create space');
    } finally {
      setCreatingSpace(false);
    }
  }

  async function handleDeleteSpace(spaceId: string) {
    try {
      await apiClient.deleteSpace(spaceId);
      setSelectedSpaceIds((prev) => prev.filter((id) => id !== spaceId));
      await loadOverview();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to delete space');
    }
  }

  function toggleChartSpace(spaceId: string) {
    setSelectedSpaceIds((prev) =>
      prev.includes(spaceId) ? prev.filter((id) => id !== spaceId) : [...prev, spaceId]
    );
  }

  if (!authChecked) {
    return (
      <main className="login-wrapper">
        <p className="summary-label">Loading Hestia&apos;s Harmony…</p>
      </main>
    );
  }

  if (!principal) {
    return (
      <LoginView
        onAuthenticated={(p) => {
          setPrincipal(p);
          setKioskMode(p.type === 'kiosk');
        }}
      />
    );
  }

  const isAdmin = principal.type === 'user' && principal.role === 'admin';

  return (
    <div className={`app-shell ${kioskMode ? 'kiosk-mode' : ''}`}>
      <header className="topbar">
        <div className="brand">
          <img src="/icon.svg" alt="" width={28} height={28} />
          <h1>Hestia&apos;s Harmony</h1>
          {overview?.syntheticDemoMode && (
            <span className="badge badge-warn">Synthetic Temp-Only Demo</span>
          )}
          <span className={`badge ${liveConnected ? 'badge-accent' : 'badge-subtle'}`}>
            {liveConnected ? 'Live SSE' : 'Polling'}
          </span>
        </div>

        <div className="topbar-actions">
          <button
            type="button"
            className="btn"
            onClick={() => setTheme((t) => (t === 'light' ? 'dark' : 'light'))}
          >
            {theme === 'light' ? 'Dark Mode' : 'Light Mode'}
          </button>
          <button
            type="button"
            className="btn"
            aria-pressed={kioskMode}
            onClick={() => setKioskMode((k) => !k)}
          >
            {kioskMode ? 'Exit Kiosk' : 'Kiosk View'}
          </button>
          {!kioskMode && (
            <button type="button" className="btn" onClick={() => void handleSignOut()}>
              Sign out ({principal.username})
            </button>
          )}
        </div>
      </header>

      <main className="main-content">
        {error && (
          <div className="error-banner" role="alert">
            <span>{error}</span>
            <button type="button" className="btn btn-chip" onClick={() => setError(null)}>
              Dismiss
            </button>
          </div>
        )}

        {!overview && overviewLoading && (
          <section className="card" aria-busy="true">
            <p className="summary-label">Loading climate spaces…</p>
          </section>
        )}

        {overview && (
          <section className="card summary-banner" aria-label="Whole-house indoor climate summary">
            <div className="summary-metric">
              <span className="summary-label">Indoor Average</span>
              <span className="summary-value">
                {overview.indoorSummary.averageTemperatureC != null
                  ? `${overview.indoorSummary.averageTemperatureC.toFixed(1)} °C`
                  : '—'}
              </span>
              <span className="badge badge-subtle">
                {overview.indoorSummary.evidenceType} · {overview.indoorSummary.includedSpaceCount} indoor
                {overview.indoorSummary.includedSpaceCount === 1 ? ' space' : ' spaces'}
              </span>
            </div>

            <div className="summary-metric">
              <span className="summary-label">Indoor Range (Min / Max)</span>
              <span className="summary-value" style={{ fontSize: '1.35rem' }}>
                {overview.indoorSummary.minTemperatureC != null &&
                overview.indoorSummary.maxTemperatureC != null
                  ? `${overview.indoorSummary.minTemperatureC.toFixed(1)} – ${overview.indoorSummary.maxTemperatureC.toFixed(1)} °C`
                  : '—'}
              </span>
              <span className="badge badge-indoor">Outdoor &amp; patio excluded</span>
            </div>

            {overview.indoorSummary.dataIncomplete && (
              <div className="summary-metric">
                <span className="badge badge-warn">Partial indoor data</span>
                <span style={{ fontSize: '0.8rem', color: 'var(--text-secondary)' }}>
                  One or more indoor sensors are stale or have no readings.
                </span>
              </div>
            )}
          </section>
        )}

        <section aria-labelledby="spaces-heading">
          <h2 id="spaces-heading" className="sr-only">
            Measurement Spaces
          </h2>
          {overview && overview.spaces.length === 0 ? (
            <div className="card">
              <p className="summary-label">No measurement spaces configured yet.</p>
            </div>
          ) : (
            <div className="spaces-grid">
              {overview?.spaces.map((space) => (
                <SpaceCard
                  key={space.id}
                  space={space}
                  selectedForChart={selectedSpaceIds.includes(space.id)}
                  onToggleChart={toggleChartSpace}
                  canDelete={isAdmin && !kioskMode}
                  onDelete={handleDeleteSpace}
                />
              ))}
            </div>
          )}
        </section>

        <section className="card" aria-label="Temperature history comparison">
          <div className="chart-controls">
            <div>
              <h2 style={{ margin: 0, fontSize: '1.1rem' }}>Temperature History &amp; Comparison</h2>
              <p style={{ margin: '0.15rem 0 0', fontSize: '0.82rem', color: 'var(--text-secondary)' }}>
                Dashed line indicates outdoor reference. Statistics use time-weighted integration.
              </p>
            </div>
            <div className="chip-group" role="group" aria-label="History time range">
              {(['24h', '7d', '30d'] as HistoryRange[]).map((r) => (
                <button
                  key={r}
                  type="button"
                  aria-pressed={range === r}
                  className={`btn btn-chip ${range === r ? 'active' : ''}`}
                  onClick={() => setRange(r)}
                >
                  {r}
                </button>
              ))}
            </div>
          </div>
          <TemperatureChart history={history} loading={historyLoading} />
        </section>

        {isAdmin && !kioskMode && (
          <section className="card" aria-label="Manage measurement spaces">
            <h2 style={{ margin: '0 0 0.85rem', fontSize: '1.05rem' }}>Add Measurement Space</h2>
            <form onSubmit={handleCreateSpace} className="form-inline">
              <div className="field" style={{ flex: '1 1 220px' }}>
                <label htmlFor="new-space-name">Space Name</label>
                <input
                  id="new-space-name"
                  placeholder="e.g. Guest Room or South Balcony"
                  value={newSpaceName}
                  onChange={(e) => setNewSpaceName(e.target.value)}
                  required
                />
              </div>
              <div className="field" style={{ flex: '0 1 200px' }}>
                <label htmlFor="new-space-zone">Zone Type</label>
                <select
                  id="new-space-zone"
                  value={newSpaceZone}
                  onChange={(e) => setNewSpaceZone(e.target.value as ZoneType)}
                >
                  <option value="indoor">Indoor</option>
                  <option value="sheltered_outdoor">Sheltered Outdoor</option>
                  <option value="outdoor">Outdoor</option>
                </select>
              </div>
              <button type="submit" className="btn btn-primary" disabled={creatingSpace}>
                {creatingSpace ? 'Adding…' : 'Add Space'}
              </button>
            </form>
          </section>
        )}
      </main>
    </div>
  );
}
