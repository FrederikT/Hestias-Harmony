import { FormEvent, useCallback, useEffect, useRef, useState } from 'react';
import { apiClient, IS_STATIC_DEMO, setStoredKioskToken } from './api/client';
import { ComfortProfilePanel } from './components/ComfortProfilePanel';
import { ForecastPanel } from './components/ForecastPanel';
import { LoginView } from './components/LoginView';
import { MonthlyReportsPanel } from './components/MonthlyReportsPanel';
import { NotificationInbox } from './components/NotificationInbox';
import { SensorHealthPanel } from './components/SensorHealthPanel';
import { SpaceCard } from './components/SpaceCard';
import { TemperatureChart } from './components/TemperatureChart';
import { ThemeIconButton } from './components/ThemeIconButton';
import { useI18n } from './i18n/I18nContext';
import type {
  Dashboard,
  DashboardWidget,
  HistoryResponse,
  HouseOverview,
  Principal,
  WidgetType,
  ZoneType,
} from './types/climate';

type ThemeMode = 'light' | 'dark';
type HistoryRange = '24h' | '7d' | '30d';

const DEFAULT_WIDGETS: DashboardWidget[] = [
  { id: 'w-summary', type: 'indoor_summary', title: 'Indoor Summary' },
  { id: 'w-spaces', type: 'spaces_grid', title: 'Measurement Spaces' },
  { id: 'w-history', type: 'history_comparison', title: 'History & Comparison' },
  { id: 'w-sensors', type: 'sensor_health', title: 'Sensors & Calibration' },
];

const DEVICE_DASHBOARD_KEY = 'hestia_device_default_dashboard';

export function App() {
  const { lang, toggleLang, t } = useI18n();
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

  // Configurable dashboards & per-device default view (FR-012, FR-013)
  const [dashboards, setDashboards] = useState<Dashboard[]>([]);
  const [activeWidgets, setActiveWidgets] = useState<DashboardWidget[]>(DEFAULT_WIDGETS);
  const [activeDashboardId, setActiveDashboardId] = useState<string>('');
  const [newDashboardName, setNewDashboardName] = useState('');
  const [editingWidgets, setEditingWidgets] = useState(false);
  const [exportingCSV, setExportingCSV] = useState(false);
  const [activeSection, setActiveSection] = useState<'overview' | 'history' | 'forecast' | 'sensors' | 'reports'>('overview');

  const debounceRef = useRef<number | null>(null);

  useEffect(() => {
    const ids: Array<'overview' | 'history' | 'forecast' | 'sensors' | 'reports'> = [
      'overview',
      'history',
      'forecast',
      'sensors',
      'reports',
    ];
    const observer = new IntersectionObserver(
      (entries) => {
        for (const entry of entries) {
          if (entry.isIntersecting) {
            const matched = ids.find((id) => `sec-${id}` === entry.target.id);
            if (matched) setActiveSection(matched);
          }
        }
      },
      { rootMargin: '-25% 0px -60% 0px', threshold: 0.01 },
    );
    for (const id of ids) {
      const el = document.getElementById(`sec-${id}`);
      if (el) observer.observe(el);
    }
    return () => observer.disconnect();
  }, [overview, principal, kioskMode]);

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
    apiClient
      .listDashboards()
      .then((res) => {
        setDashboards(res.items);
        const deviceDefault = window.localStorage.getItem(DEVICE_DASHBOARD_KEY);
        const chosen =
          res.items.find((d) => d.id === deviceDefault) ??
          res.items.find((d) => d.id === principal.defaultDashboardId) ??
          res.items.find((d) => d.isDefault);
        if (chosen && chosen.widgets.length > 0) {
          setActiveDashboardId(chosen.id);
          setActiveWidgets(chosen.widgets);
        }
      })
      .catch(() => {
        // Keep DEFAULT_WIDGETS fallback
      });

    let eventSource: EventSource | null = null;
    if (IS_STATIC_DEMO) {
      setLiveConnected(true);
    } else if (principal.type === 'user' && typeof EventSource !== 'undefined') {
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
    }, IS_STATIC_DEMO ? 15000 : 30000);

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

  function hasWidget(type: WidgetType): boolean {
    return activeWidgets.some((w) => w.type === type);
  }

  function toggleWidget(type: WidgetType, title: string) {
    setActiveWidgets((prev) => {
      if (prev.some((w) => w.type === type)) {
        return prev.filter((w) => w.type !== type);
      }
      return [...prev, { id: `w-${type}`, type, title }];
    });
  }

  async function handleSaveDashboard(e: FormEvent) {
    e.preventDefault();
    if (!newDashboardName.trim()) return;
    try {
      const saved = await apiClient.saveDashboard({
        name: newDashboardName.trim(),
        isDefault: dashboards.length === 0,
        widgets: activeWidgets,
      });
      setDashboards((prev) => [...prev.filter((d) => d.id !== saved.id), saved]);
      setActiveDashboardId(saved.id);
      window.localStorage.setItem(DEVICE_DASHBOARD_KEY, saved.id);
      setNewDashboardName('');
      setEditingWidgets(false);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to save dashboard');
    }
  }

  function handleSelectDashboard(dashId: string) {
    setActiveDashboardId(dashId);
    if (!dashId) {
      setActiveWidgets(DEFAULT_WIDGETS);
      window.localStorage.removeItem(DEVICE_DASHBOARD_KEY);
      return;
    }
    const found = dashboards.find((d) => d.id === dashId);
    if (found) {
      setActiveWidgets(found.widgets);
      window.localStorage.setItem(DEVICE_DASHBOARD_KEY, found.id);
    }
  }

  async function handleStartSession(spaceId: string, goal: string) {
    try {
      await apiClient.startSession(spaceId, goal);
      await loadOverview();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to start ventilation session');
    }
  }

  async function handleStopSession(sessionId: string) {
    try {
      await apiClient.stopSession(sessionId);
      await loadOverview();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to stop ventilation session');
    }
  }

  async function handleExportCSV() {
    if (selectedSpaceIds.length === 0 || exportingCSV) return;
    setExportingCSV(true);
    try {
      await apiClient.downloadCSV(selectedSpaceIds, range);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to export CSV');
    } finally {
      setExportingCSV(false);
    }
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
        theme={theme}
        onToggleTheme={() => setTheme((cur) => (cur === 'light' ? 'dark' : 'light'))}
        onAuthenticated={(p) => {
          setPrincipal(p);
          setKioskMode(p.type === 'kiosk');
        }}
      />
    );
  }

  const isAdmin = principal.type === 'user' && principal.role === 'admin';
  const widgetLabels: Record<WidgetType, string> = {
    indoor_summary: t.widgetIndoorSummary,
    spaces_grid: t.widgetSpacesGrid,
    history_comparison: t.widgetHistoryComparison,
    sensor_health: t.widgetSensorHealth,
  };

  return (
    <div className={`app-shell ${kioskMode ? 'kiosk-mode' : ''}`}>
      <header className="topbar">
        <div className="topbar-inner">
          <a href="#sec-overview" className="brand" aria-label="Hestia's Harmony">
            <img src={`${import.meta.env.BASE_URL}logo.png`} alt="Hestia's Harmony" className="brand-logo" width={40} height={40} />
            <div className="brand-text">
              <h1>Hestia&apos;s Harmony</h1>
              <span className="brand-sub">{t.brandSubtitle}</span>
            </div>
          </a>

          {!kioskMode && (
            <nav className="hh-nav" aria-label="Main navigation">
              <a
                href="#sec-overview"
                className={`hh-nav-link ${activeSection === 'overview' ? 'active' : ''}`}
                onClick={() => setActiveSection('overview')}
              >
                {t.navOverview}
              </a>
              <a
                href="#sec-history"
                className={`hh-nav-link ${activeSection === 'history' ? 'active' : ''}`}
                onClick={() => setActiveSection('history')}
              >
                {t.navHistory}
              </a>
              <a
                href="#sec-forecast"
                className={`hh-nav-link ${activeSection === 'forecast' ? 'active' : ''}`}
                onClick={() => setActiveSection('forecast')}
              >
                {t.navForecast}
              </a>
              <a
                href="#sec-sensors"
                className={`hh-nav-link ${activeSection === 'sensors' ? 'active' : ''}`}
                onClick={() => setActiveSection('sensors')}
              >
                {t.navSensors}
              </a>
              <a
                href="#sec-reports"
                className={`hh-nav-link ${activeSection === 'reports' ? 'active' : ''}`}
                onClick={() => setActiveSection('reports')}
              >
                {t.navReports}
              </a>
            </nav>
          )}

          <div className="topbar-actions">
            <button
              type="button"
              className="hh-lang-btn"
              onClick={toggleLang}
              aria-label={t.switchLanguageLabel}
              title={t.switchLanguageLabel}
            >
              {lang.toUpperCase()}
            </button>
            <ThemeIconButton
              theme={theme}
              onToggle={() => setTheme((cur) => (cur === 'light' ? 'dark' : 'light'))}
            />
            {!kioskMode && (
              <button
                type="button"
                className={`btn-icon-ghost ${editingWidgets ? 'active' : ''}`}
                aria-pressed={editingWidgets}
                aria-label={editingWidgets ? t.doneEditing : t.customizeWidgets}
                title={editingWidgets ? t.doneEditing : t.customizeWidgets}
                onClick={() => setEditingWidgets((v) => !v)}
              >
                <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                  <rect x="3" y="3" width="7" height="7" rx="1" />
                  <rect x="14" y="3" width="7" height="7" rx="1" />
                  <rect x="14" y="14" width="7" height="7" rx="1" />
                  <rect x="3" y="14" width="7" height="7" rx="1" />
                </svg>
              </button>
            )}
            {principal.type !== 'kiosk' && (
              <button
                type="button"
                className={`btn-icon-ghost ${kioskMode ? 'active' : ''}`}
                aria-pressed={kioskMode}
                aria-label={kioskMode ? t.exitKiosk : t.kioskView}
                title={kioskMode ? t.exitKiosk : t.kioskView}
                onClick={() => setKioskMode((k) => !k)}
              >
                <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                  <rect x="2" y="3" width="20" height="14" rx="2" />
                  <path d="M8 21h8" />
                  <path d="M12 17v4" />
                </svg>
              </button>
            )}
            {!kioskMode && (
              <button
                type="button"
                className="btn-icon-ghost"
                aria-label={`${t.signOut} (${principal.username})`}
                title={`${t.signOut} (${principal.username})`}
                onClick={() => void handleSignOut()}
              >
                <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                  <path d="M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4" />
                  <polyline points="16 17 21 12 16 7" />
                  <line x1="21" y1="12" x2="9" y2="12" />
                </svg>
              </button>
            )}
          </div>
        </div>
      </header>

      {!kioskMode && (
        <aside className="hh-demo-bar" role="status">
          <div className="hh-demo-bar-inner">
            <div style={{ display: 'flex', alignItems: 'center', gap: '0.5rem', flexWrap: 'wrap' }}>
              {overview?.syntheticDemoMode && (
                <span className="badge badge-warn">{t.demoBadge}</span>
              )}
              <span className={`badge ${liveConnected ? 'badge-accent' : 'badge-subtle'}`}>
                {liveConnected ? t.liveSse : t.polling}
              </span>
            </div>
            <span style={{ fontSize: '0.78rem', color: 'var(--text-secondary)' }}>
              {principal.username}
            </span>
          </div>
        </aside>
      )}

      <main className="main-content" id="sec-overview">
        {error && (
          <div className="error-banner" role="alert">
            <span>{error}</span>
            <button type="button" className="btn btn-chip" onClick={() => setError(null)}>
              {t.dismiss}
            </button>
          </div>
        )}

        {!overview && overviewLoading && (
          <section className="card" aria-busy="true">
            <p className="summary-label">{t.loadingSpaces}</p>
          </section>
        )}

        {editingWidgets && !kioskMode && (
          <section className="card" aria-label={t.configureWidgetsTitle}>
            <h2 style={{ margin: '0 0 0.65rem', fontSize: '1.05rem' }}>{t.configureWidgetsTitle}</h2>
            <div className="chip-group" style={{ marginBottom: '0.85rem' }}>
              {DEFAULT_WIDGETS.map((w) => (
                <button
                  key={w.type}
                  type="button"
                  aria-pressed={hasWidget(w.type)}
                  className={`btn btn-chip ${hasWidget(w.type) ? 'active' : ''}`}
                  onClick={() => toggleWidget(w.type, w.title)}
                >
                  {hasWidget(w.type) ? '✓ ' : '+ '}
                  {widgetLabels[w.type]}
                </button>
              ))}
            </div>
            <div className="form-inline">
              {dashboards.length > 0 && (
                <div className="field" style={{ flex: '0 1 220px' }}>
                  <label htmlFor="device-dashboard-select">{t.deviceDefaultView}</label>
                  <select
                    id="device-dashboard-select"
                    value={activeDashboardId}
                    onChange={(e) => handleSelectDashboard(e.target.value)}
                  >
                    <option value="">{t.defaultAllWidgets}</option>
                    {dashboards.map((d) => (
                      <option key={d.id} value={d.id}>
                        {d.name}
                      </option>
                    ))}
                  </select>
                </div>
              )}
              {isAdmin && (
                <form onSubmit={handleSaveDashboard} className="form-inline" style={{ flex: '1 1 260px' }}>
                  <div className="field" style={{ flex: '1 1 180px' }}>
                    <label htmlFor="new-dashboard-name">{t.saveDashboard}</label>
                    <input
                      id="new-dashboard-name"
                      placeholder={t.dashboardNamePlaceholder}
                      value={newDashboardName}
                      onChange={(e) => setNewDashboardName(e.target.value)}
                      required
                    />
                  </div>
                  <button type="submit" className="btn btn-primary">
                    {t.saveDashboard}
                  </button>
                </form>
              )}
            </div>
          </section>
        )}

        {overview && hasWidget('indoor_summary') && (
          <section className="card summary-banner" aria-label={t.widgetIndoorSummary}>
            <div className="summary-metric">
              <span className="summary-label">{t.indoorAverage}</span>
              <span className="summary-value">
                {overview.indoorSummary.averageTemperatureC != null
                  ? `${overview.indoorSummary.averageTemperatureC.toFixed(1)} °C`
                  : '—'}
              </span>
              <span className="badge badge-subtle">
                {t.indoorSummaryDerived(overview.indoorSummary.includedSpaceCount)}
              </span>
            </div>

            <div className="summary-metric">
              <span className="summary-label">{t.indoorRange}</span>
              <span className="summary-value" style={{ fontSize: '1.35rem' }}>
                {overview.indoorSummary.minTemperatureC != null &&
                overview.indoorSummary.maxTemperatureC != null
                  ? `${overview.indoorSummary.minTemperatureC.toFixed(1)} – ${overview.indoorSummary.maxTemperatureC.toFixed(1)} °C`
                  : '—'}
              </span>
              <span className="badge badge-indoor">{t.outdoorExcluded}</span>
            </div>

            {overview.indoorSummary.dataIncomplete && (
              <div className="summary-metric">
                <span className="badge badge-warn">{t.incomplete}</span>
              </div>
            )}
          </section>
        )}

        {hasWidget('spaces_grid') && (
          <section aria-labelledby="spaces-heading">
            <h2 id="spaces-heading" className="sr-only">
              {t.widgetSpacesGrid}
            </h2>
            {overview && overview.spaces.length === 0 ? (
              <div className="card">
                <p className="summary-label">{t.noIndoorData}</p>
              </div>
            ) : (
              <div className="spaces-grid">
                {overview?.spaces.map((space) => (
                  <SpaceCard
                    key={space.id}
                    space={space}
                    selectedForChart={selectedSpaceIds.includes(space.id)}
                    onToggleChart={toggleChartSpace}
                    canManageSessions={principal.type === 'user' && !kioskMode}
                    onStartSession={handleStartSession}
                    onStopSession={handleStopSession}
                    canDelete={isAdmin && !kioskMode}
                    onDelete={handleDeleteSpace}
                  />
                ))}
              </div>
            )}
          </section>
        )}

        {hasWidget('history_comparison') && (
          <section className="card" id="sec-history" aria-label={t.historyTitle}>
            <div className="chart-controls">
              <div>
                <h2 style={{ margin: 0, fontSize: '1.1rem' }}>{t.historyTitle}</h2>
                <p style={{ margin: '0.15rem 0 0', fontSize: '0.82rem', color: 'var(--text-secondary)' }}>
                  {t.historySubtitle}
                </p>
              </div>
              <div className="chip-group" role="group" aria-label={t.historyTitle}>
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
                <button
                  type="button"
                  className="btn btn-chip"
                  disabled={selectedSpaceIds.length === 0 || exportingCSV}
                  onClick={() => void handleExportCSV()}
                >
                  {exportingCSV ? t.exporting : t.exportCsv}
                </button>
              </div>
            </div>
            <TemperatureChart history={history} loading={historyLoading} />
          </section>
        )}

        {overview && !kioskMode && (
          <div id="sec-forecast">
            <ForecastPanel spaces={overview.spaces} />
          </div>
        )}

        {overview && hasWidget('sensor_health') && !kioskMode && (
          <div id="sec-sensors">
            <SensorHealthPanel
              spaces={overview.spaces}
              isAdmin={isAdmin}
              onUpdated={() => void loadOverview()}
            />
          </div>
        )}

        {principal.type === 'user' && !kioskMode && <NotificationInbox />}

        {principal.type === 'user' && !kioskMode && (
          <div id="sec-reports">
            <MonthlyReportsPanel isAdmin={isAdmin} />
          </div>
        )}

        {overview && !kioskMode && (
          <ComfortProfilePanel
            spaces={overview.spaces}
            isAdmin={isAdmin}
            onUpdated={() => void loadOverview()}
          />
        )}

        {isAdmin && !kioskMode && (
          <section className="card" aria-label={t.addSpaceTitle}>
            <h2 style={{ margin: '0 0 0.85rem', fontSize: '1.05rem' }}>{t.addSpaceTitle}</h2>
            <form onSubmit={handleCreateSpace} className="form-inline">
              <div className="field" style={{ flex: '1 1 220px' }}>
                <label htmlFor="new-space-name">{t.spaceNameLabel}</label>
                <input
                  id="new-space-name"
                  placeholder={t.spaceNamePlaceholder}
                  value={newSpaceName}
                  onChange={(e) => setNewSpaceName(e.target.value)}
                  required
                />
              </div>
              <div className="field" style={{ flex: '0 1 200px' }}>
                <label htmlFor="new-space-zone">{t.zoneTypeLabel}</label>
                <select
                  id="new-space-zone"
                  value={newSpaceZone}
                  onChange={(e) => setNewSpaceZone(e.target.value as ZoneType)}
                >
                  <option value="indoor">{t.zone.indoor}</option>
                  <option value="sheltered_outdoor">{t.zone.sheltered_outdoor}</option>
                  <option value="outdoor">{t.zone.outdoor}</option>
                </select>
              </div>
              <button type="submit" className="btn btn-primary" disabled={creatingSpace}>
                {creatingSpace ? t.adding : t.addSpaceBtn}
              </button>
            </form>
          </section>
        )}
      </main>

      {!kioskMode && (
        <nav className="hh-bottom-nav" aria-label="Mobile navigation">
          <a href="#sec-overview" className="hh-bottom-nav-item">
            <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
              <path d="m3 9 9-7 9 7v11a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z" />
            </svg>
            <span>{t.navOverview}</span>
          </a>
          <a href="#sec-history" className="hh-bottom-nav-item">
            <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
              <polyline points="22 12 18 12 15 21 9 3 6 12 2 12" />
            </svg>
            <span>{t.navHistory}</span>
          </a>
          <a href="#sec-forecast" className="hh-bottom-nav-item">
            <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
              <path d="M17.5 19H9a7 7 0 1 1 6.71-9h1.79a4.5 4.5 0 1 1 0 9Z" />
            </svg>
            <span>{t.navForecast}</span>
          </a>
          <a href="#sec-sensors" className="hh-bottom-nav-item">
            <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
              <path d="M12 2v4" />
              <path d="M12 18v4" />
              <circle cx="12" cy="12" r="4" />
            </svg>
            <span>{t.navSensors}</span>
          </a>
          <a href="#sec-reports" className="hh-bottom-nav-item">
            <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
              <path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z" />
              <polyline points="14 2 14 8 20 8" />
            </svg>
            <span>{t.navReports}</span>
          </a>
        </nav>
      )}
    </div>
  );
}
