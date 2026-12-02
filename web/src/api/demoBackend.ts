import type {
  ComfortEvaluation,
  ComfortProfile,
  Dashboard,
  DashboardWidget,
  HistoryResponse,
  HistorySeries,
  HouseOverview,
  MonthlyReport,
  MonthlySpaceReport,
  NotificationItem,
  Principal,
  Sensor,
  SensorCalibration,
  SentinelForwarderStatus,
  SpaceAnalytics,
  SpaceOverview,
  TimeSeriesPoint,
  VentilationRecommendation,
  VentilationSession,
  WeatherForecastSnapshot,
  ZoneType,
} from '../types/climate';

interface DemoSpaceRecord {
  id: string;
  name: string;
  zoneType: ZoneType;
  outdoorReferenceSpaceId: string | null;
  baseTempC: number;
  amplitudeC: number;
  phaseOffsetHours: number;
}

const DEMO_PRINCIPAL: Principal = {
  type: 'user',
  id: 'demo-admin',
  username: 'demo',
  role: 'admin',
  defaultDashboardId: 'dash-default',
};

let signedInPrincipal: Principal | null = DEMO_PRINCIPAL;
let nextId = 100;

function makeId(prefix: string): string {
  nextId += 1;
  return `${prefix}-${nextId}`;
}

function round1(v: number): number {
  return Math.round(v * 10) / 10;
}

function round2(v: number): number {
  return Math.round(v * 100) / 100;
}

const spaces: DemoSpaceRecord[] = [
  {
    id: 'space-living',
    name: 'Living Area',
    zoneType: 'indoor',
    outdoorReferenceSpaceId: 'space-garden',
    baseTempC: 24.4,
    amplitudeC: 1.4,
    phaseOffsetHours: -2,
  },
  {
    id: 'space-study',
    name: 'Study',
    zoneType: 'indoor',
    outdoorReferenceSpaceId: 'space-garden',
    baseTempC: 21.6,
    amplitudeC: 1.1,
    phaseOffsetHours: -1.5,
  },
  {
    id: 'space-patio',
    name: 'Covered Patio',
    zoneType: 'sheltered_outdoor',
    outdoorReferenceSpaceId: null,
    baseTempC: 19.2,
    amplitudeC: 3.1,
    phaseOffsetHours: -0.5,
  },
  {
    id: 'space-garden',
    name: 'Garden North',
    zoneType: 'outdoor',
    outdoorReferenceSpaceId: null,
    baseTempC: 17.6,
    amplitudeC: 4.4,
    phaseOffsetHours: 0,
  },
];

const sensors: Sensor[] = [
  {
    id: 'sensor-living',
    spaceId: 'space-living',
    sourceSystem: 'synthetic',
    externalDeviceId: 'sim-living-temp-01',
    displayName: 'Living Area Sensor',
    batteryPercent: 94,
    availability: 'online',
    lastSeenAtUtc: new Date().toISOString(),
    sentinelForwardEnabled: false,
    sentinelExternalDeviceId: null,
    createdAtUtc: new Date(Date.now() - 45 * 86400_000).toISOString(),
  },
  {
    id: 'sensor-study',
    spaceId: 'space-study',
    sourceSystem: 'synthetic',
    externalDeviceId: 'sim-study-temp-02',
    displayName: 'Study Sensor',
    batteryPercent: 88,
    availability: 'online',
    lastSeenAtUtc: new Date().toISOString(),
    sentinelForwardEnabled: false,
    sentinelExternalDeviceId: null,
    createdAtUtc: new Date(Date.now() - 45 * 86400_000).toISOString(),
  },
  {
    id: 'sensor-patio',
    spaceId: 'space-patio',
    sourceSystem: 'synthetic',
    externalDeviceId: 'sim-patio-temp-03',
    displayName: 'Covered Patio Sensor',
    batteryPercent: 79,
    availability: 'online',
    lastSeenAtUtc: new Date().toISOString(),
    sentinelForwardEnabled: false,
    sentinelExternalDeviceId: null,
    createdAtUtc: new Date(Date.now() - 45 * 86400_000).toISOString(),
  },
  {
    id: 'sensor-garden',
    spaceId: 'space-garden',
    sourceSystem: 'synthetic',
    externalDeviceId: 'sim-garden-temp-04',
    displayName: 'Garden North Sensor',
    batteryPercent: 83,
    availability: 'online',
    lastSeenAtUtc: new Date().toISOString(),
    sentinelForwardEnabled: false,
    sentinelExternalDeviceId: null,
    createdAtUtc: new Date(Date.now() - 45 * 86400_000).toISOString(),
  },
];

const calibrations: Record<string, SensorCalibration[]> = {
  'sensor-living': [
    {
      id: 'cal-1',
      sensorId: 'sensor-living',
      metricType: 'temperature',
      offsetValue: -0.2,
      reason: 'Reference thermometer check',
      validFromUtc: new Date(Date.now() - 14 * 86400_000).toISOString(),
    },
  ],
};

const dashboards: Dashboard[] = [
  {
    id: 'dash-default',
    name: 'Default',
    isDefault: true,
    widgets: [
      { id: 'w-summary', type: 'indoor_summary', title: 'Indoor Summary' },
      { id: 'w-spaces', type: 'spaces_grid', title: 'Measurement Spaces' },
      { id: 'w-history', type: 'history_comparison', title: 'History & Comparison' },
      { id: 'w-sensors', type: 'sensor_health', title: 'Sensors & Calibration' },
    ],
    createdAtUtc: new Date(Date.now() - 30 * 86400_000).toISOString(),
    updatedAtUtc: new Date(Date.now() - 2 * 86400_000).toISOString(),
  },
];

const comfortProfiles: ComfortProfile[] = [
  {
    id: 'prof-living',
    spaceId: 'space-living',
    name: 'Default Baseline',
    season: 'all',
    daysOfWeek: '1,2,3,4,5,6,7',
    startTimeLocal: '00:00',
    endTimeLocal: '23:59',
    priority: 10,
    tempMinC: 19.5,
    tempMaxC: 23.0,
    quietStartLocal: '22:00',
    quietEndLocal: '07:00',
    enabled: true,
  },
  {
    id: 'prof-study',
    spaceId: 'space-study',
    name: 'Default Baseline',
    season: 'all',
    daysOfWeek: '1,2,3,4,5,6,7',
    startTimeLocal: '00:00',
    endTimeLocal: '23:59',
    priority: 10,
    tempMinC: 19.0,
    tempMaxC: 23.0,
    quietStartLocal: '22:00',
    quietEndLocal: '07:00',
    enabled: true,
  },
];

const sessions: VentilationSession[] = [];

const notifications: NotificationItem[] = [
  {
    id: 'notif-1',
    spaceId: 'space-living',
    category: 'ventilation',
    severity: 'info',
    title: 'Living Area: Favorable ventilation window',
    body: 'Indoor 24.4 °C exceeds Default Baseline target max 23.0 °C and outdoor air is 6.8 °C cooler (17.6 °C).',
    reason: 'Cooling potential: outdoor air is 6.8 °C cooler than indoors.',
    recommendedAction: 'Start ventilation',
    evidenceType: 'derived',
    readAtUtc: null,
    createdAtUtc: new Date(Date.now() - 18 * 60_000).toISOString(),
  },
];

const monthlyReports: MonthlyReport[] = [];

function getSensorOffsetForSpace(spaceId: string): number {
  const sensor = sensors.find((s) => s.spaceId === spaceId);
  if (!sensor) return 0;
  const list = calibrations[sensor.id];
  if (!list || list.length === 0) return 0;
  return list[0].offsetValue;
}

function syntheticRawTempAt(space: DemoSpaceRecord, timestampMs: number): number {
  const hours = timestampMs / 3600_000;
  const diurnal = Math.sin(((hours + space.phaseOffsetHours - 9) / 24) * Math.PI * 2) * space.amplitudeC;
  const micro = Math.sin(timestampMs / 210_000 + space.baseTempC) * 0.12;
  return round2(space.baseTempC + diurnal * 0.45 + micro);
}

function currentCorrectedTemp(space: DemoSpaceRecord, nowMs: number): { raw: number; corrected: number } {
  // Keep Living Area consistently above 23.0 C and Garden North cooler so the demo always illustrates
  // an active, explainable ventilation recommendation regardless of wall-clock time.
  const drift = Math.sin(nowMs / 45_000 + space.baseTempC) * 0.1;
  const raw = round2(space.baseTempC + drift);
  const offset = getSensorOffsetForSpace(space.id);
  return { raw, corrected: round2(raw + offset) };
}

function evaluateSpace(space: DemoSpaceRecord, nowMs: number, outdoorTempC: number | null): SpaceOverview {
  const { raw, corrected } = currentCorrectedTemp(space, nowMs);
  const observedAtUtc = new Date(nowMs).toISOString();
  const activeSession = sessions.find((s) => s.spaceId === space.id && !s.endedAtUtc) ?? null;

  const baseOverview: SpaceOverview = {
    id: space.id,
    name: space.name,
    zoneType: space.zoneType,
    outdoorReferenceSpaceId: space.outdoorReferenceSpaceId,
    capabilities: ['temperature'],
    status: 'online',
    latestReadings: [
      {
        metricType: 'temperature',
        value: corrected,
        rawValue: raw,
        unit: '°C',
        observedAtUtc,
        evidenceType: 'measured',
        qualityStatus: 'ok',
      },
    ],
    activeSession,
  };

  if (space.zoneType !== 'indoor') {
    return baseOverview;
  }

  const matchingProfiles = comfortProfiles
    .filter((p) => p.spaceId === space.id && p.enabled)
    .sort((a, b) => b.priority - a.priority);
  const profile = matchingProfiles[0] ?? {
    id: null,
    name: 'Default Baseline',
    tempMinC: 19.0,
    tempMaxC: 23.0,
  };

  const deltaVsOutdoor = outdoorTempC !== null ? round1(corrected - outdoorTempC) : null;
  baseOverview.temperatureDeltaVsOutdoorC = deltaVsOutdoor;

  const tempState =
    corrected > profile.tempMaxC ? 'too_warm' : corrected < profile.tempMinC ? 'too_cold' : 'optimal';

  const comfort: ComfortEvaluation = {
    activeProfileId: profile.id,
    activeProfileName: profile.name,
    targetTempMinC: profile.tempMinC,
    targetTempMaxC: profile.tempMaxC,
    evidenceType: 'derived',
    subStates: [
      {
        metricType: 'temperature',
        state: tempState,
        explanation:
          tempState === 'optimal'
            ? `Indoor ${corrected.toFixed(1)} °C is within target range (${profile.tempMinC.toFixed(1)}–${profile.tempMaxC.toFixed(1)} °C).`
            : `Indoor ${corrected.toFixed(1)} °C is outside ${profile.name} target (${profile.tempMinC.toFixed(1)}–${profile.tempMaxC.toFixed(1)} °C).`,
        evidenceType: 'derived',
      },
    ],
  };

  let ventilation: VentilationRecommendation;
  if (tempState === 'too_warm' && outdoorTempC !== null && outdoorTempC < corrected - 1.0) {
    const coolerBy = round1(corrected - outdoorTempC);
    ventilation = {
      action: 'ventilate_now',
      goals: ['cooling'],
      priority: 85,
      reasons: [
        `Indoor ${corrected.toFixed(1)} °C exceeds ${profile.name} target max ${profile.tempMaxC.toFixed(1)} °C and outdoor air is ${coolerBy.toFixed(1)} °C cooler (${outdoorTempC.toFixed(1)} °C).`,
        `Temperature-only baseline: outdoor air (${outdoorTempC.toFixed(1)} °C) is cooler than indoors (${corrected.toFixed(1)} °C); air quality/humidity not measured.`,
      ],
      evidenceType: 'derived',
    };
  } else if (tempState === 'too_warm' && outdoorTempC !== null && outdoorTempC >= corrected) {
    ventilation = {
      action: 'avoid_ventilation',
      goals: ['heat_protection'],
      priority: 75,
      reasons: ['Outdoor air is warmer than indoors; keep windows closed to avoid heat gain.'],
      evidenceType: 'derived',
    };
  } else if (tempState === 'too_warm') {
    ventilation = {
      action: 'monitor',
      goals: ['cooling'],
      priority: 40,
      reasons: [
        outdoorTempC === null
          ? `Indoor ${corrected.toFixed(1)} °C exceeds ${profile.name} target max ${profile.tempMaxC.toFixed(1)} °C, but no outdoor temperature reference is available.`
          : `Indoor ${corrected.toFixed(1)} °C exceeds ${profile.name} target max ${profile.tempMaxC.toFixed(1)} °C, but outdoor air (${outdoorTempC.toFixed(1)} °C) offers insufficient cooling delta.`,
      ],
      evidenceType: 'derived',
    };
  } else if (tempState === 'too_cold') {
    ventilation = {
      action: 'avoid_ventilation',
      goals: ['warmth_retention'],
      priority: 60,
      reasons: [
        `Indoor ${corrected.toFixed(1)} °C is below ${profile.name} target min ${profile.tempMinC.toFixed(1)} °C; keep windows closed to preserve warmth.`,
      ],
      evidenceType: 'derived',
    };
  } else {
    ventilation = {
      action: 'monitor',
      goals: [],
      priority: 20,
      reasons: [
        `Indoor ${corrected.toFixed(1)} °C is within ${profile.name} target (${profile.tempMinC.toFixed(1)}–${profile.tempMaxC.toFixed(1)} °C). No temperature-driven ventilation needed.`,
      ],
      evidenceType: 'derived',
    };
  }

  baseOverview.comfort = comfort;
  baseOverview.ventilation = ventilation;
  baseOverview.advisorySummary = ventilation.reasons[0];
  baseOverview.advisoryEvidenceType = 'derived';
  return baseOverview;
}

function buildMonthlyReport(year: number, month: number): MonthlyReport {
  const spaceReports: MonthlySpaceReport[] = spaces.map((s) => {
    const minTemp = round1(s.baseTempC - s.amplitudeC * 0.7);
    const maxTemp = round1(s.baseTempC + s.amplitudeC * 0.7);
    const avgTemp = round1(s.baseTempC - 0.3);
    const spaceSessions = sessions.filter((sess) => sess.spaceId === s.id);
    return {
      spaceId: s.id,
      spaceName: s.name,
      zoneType: s.zoneType,
      minTempC: minTemp,
      maxTempC: maxTemp,
      timeWeightedAvgC: avgTemp,
      sampleCount: 1440,
      dataIncomplete: false,
      missingMetrics: ['humidity', 'co2'],
      sessionCount: s.zoneType === 'indoor' ? Math.max(spaceSessions.length, 6) : 0,
      achievedSessions: s.zoneType === 'indoor' ? Math.max(spaceSessions.length, 5) : 0,
    };
  });

  const indoorReports = spaceReports.filter((r) => r.zoneType === 'indoor');
  const indoorAvg =
    indoorReports.length > 0
      ? round1(indoorReports.reduce((acc, r) => acc + (r.timeWeightedAvgC ?? 0), 0) / indoorReports.length)
      : null;
  const indoorMin =
    indoorReports.length > 0 ? Math.min(...indoorReports.map((r) => r.minTempC ?? 99)) : null;
  const indoorMax =
    indoorReports.length > 0 ? Math.max(...indoorReports.map((r) => r.maxTempC ?? -99)) : null;

  return {
    id: makeId('report'),
    year,
    month,
    timezone: Intl.DateTimeFormat().resolvedOptions().timeZone || 'Europe/Berlin',
    createdAtUtc: new Date().toISOString(),
    payload: {
      indoorAverageTempC: indoorAvg,
      indoorMinTempC: indoorMin,
      indoorMaxTempC: indoorMax,
      prevMonthIndoorAvgDeltaC: -0.4,
      totalVentilationSessions: indoorReports.reduce((acc, r) => acc + r.sessionCount, 0),
      spaces: spaceReports,
      evidenceType: 'derived',
      notes: ['Temperature-only mode: no humidity or CO₂ sensors attached.'],
    },
  };
}

// Seed one previous-month report so the Monthly Reports panel is immediately informative
(() => {
  const now = new Date();
  const prev = new Date(Date.UTC(now.getUTCFullYear(), now.getUTCMonth() - 1, 1));
  monthlyReports.push(buildMonthlyReport(prev.getUTCFullYear(), prev.getUTCMonth() + 1));
})();

export const demoBackend = {
  getMe: async (): Promise<Principal> => {
    const kioskToken = typeof window !== 'undefined' ? window.sessionStorage.getItem('hestia_kiosk_token') : null;
    if (kioskToken) {
      return {
        type: 'kiosk',
        id: 'demo-kiosk',
        username: 'wall-display',
        role: 'kiosk',
        defaultDashboardId: 'dash-default',
      };
    }
    if (!signedInPrincipal) {
      throw new Error('Unauthorized');
    }
    return signedInPrincipal;
  },

  login: async (username: string): Promise<Principal> => {
    signedInPrincipal = {
      ...DEMO_PRINCIPAL,
      username: username.trim() || 'demo',
    };
    return signedInPrincipal;
  },

  logout: async (): Promise<void> => {
    signedInPrincipal = null;
  },

  getOverview: async (): Promise<HouseOverview> => {
    const nowMs = Date.now();
    const defaultOutdoor = spaces.find((s) => s.zoneType === 'outdoor');

    const evaluated = spaces.map((s) => {
      const refSpace =
        (s.outdoorReferenceSpaceId ? spaces.find((o) => o.id === s.outdoorReferenceSpaceId) : null) ??
        defaultOutdoor;
      const outdoorTempC = refSpace ? currentCorrectedTemp(refSpace, nowMs).corrected : null;
      return evaluateSpace(s, nowMs, outdoorTempC);
    });
    const indoorTemps = evaluated
      .filter((s) => s.zoneType === 'indoor')
      .map((s) => s.latestReadings[0]?.value)
      .filter((v): v is number => typeof v === 'number');

    const avg =
      indoorTemps.length > 0
        ? round1(indoorTemps.reduce((sum, v) => sum + v, 0) / indoorTemps.length)
        : null;

    return {
      generatedAtUtc: new Date(nowMs).toISOString(),
      syntheticDemoMode: true,
      indoorSummary: {
        includedSpaceCount: indoorTemps.length,
        averageTemperatureC: avg,
        minTemperatureC: indoorTemps.length > 0 ? Math.min(...indoorTemps) : null,
        maxTemperatureC: indoorTemps.length > 0 ? Math.max(...indoorTemps) : null,
        evidenceType: 'derived',
        dataIncomplete: false,
      },
      spaces: evaluated,
    };
  },

  getHistory: async (spaceIds: string[], range: '24h' | '7d' | '30d'): Promise<HistoryResponse> => {
    const nowMs = Date.now();
    const hours = range === '24h' ? 24 : range === '7d' ? 24 * 7 : 24 * 30;
    const stepMinutes = range === '24h' ? 30 : range === '7d' ? 60 : 240;
    const fromMs = nowMs - hours * 3600_000;
    const stepMs = stepMinutes * 60_000;

    const series: HistorySeries[] = spaceIds
      .map((id) => spaces.find((s) => s.id === id))
      .filter((s): s is DemoSpaceRecord => Boolean(s))
      .map((space) => {
        const offset = getSensorOffsetForSpace(space.id);
        const points: TimeSeriesPoint[] = [];
        for (let t = fromMs; t <= nowMs; t += stepMs) {
          const raw = syntheticRawTempAt(space, t);
          points.push({
            observedAtUtc: new Date(t).toISOString(),
            value: round2(raw + offset),
            rawValue: raw,
            qualityStatus: 'ok',
          });
        }
        const vals = points.map((p) => p.value);
        const avg = vals.length > 0 ? round1(vals.reduce((a, b) => a + b, 0) / vals.length) : null;
        return {
          spaceId: space.id,
          spaceName: space.name,
          zoneType: space.zoneType,
          unit: '°C',
          points,
          stats: {
            min: vals.length > 0 ? round1(Math.min(...vals)) : null,
            max: vals.length > 0 ? round1(Math.max(...vals)) : null,
            timeWeightedAvg: avg,
            sampleCount: vals.length,
            dataIncomplete: false,
          },
        };
      });

    return {
      metric: 'temperature',
      fromUtc: new Date(fromMs).toISOString(),
      toUtc: new Date(nowMs).toISOString(),
      series,
    };
  },

  createSpace: async (payload: {
    name: string;
    zoneType: ZoneType;
    outdoorReferenceSpaceId?: string | null;
  }) => {
    const created: DemoSpaceRecord = {
      id: makeId('space'),
      name: payload.name,
      zoneType: payload.zoneType,
      outdoorReferenceSpaceId: payload.outdoorReferenceSpaceId ?? null,
      baseTempC: payload.zoneType === 'indoor' ? 21.8 : payload.zoneType === 'sheltered_outdoor' ? 19.0 : 17.5,
      amplitudeC: payload.zoneType === 'indoor' ? 1.2 : 3.5,
      phaseOffsetHours: -1,
    };
    spaces.push(created);
    return created;
  },

  deleteSpace: async (spaceId: string): Promise<void> => {
    const idx = spaces.findIndex((s) => s.id === spaceId);
    if (idx >= 0) spaces.splice(idx, 1);
    for (const sensor of sensors) {
      if (sensor.spaceId === spaceId) sensor.spaceId = null;
    }
  },

  listSensors: async (): Promise<{ items: Sensor[] }> => {
    const nowIso = new Date().toISOString();
    return {
      items: sensors.map((s) => ({ ...s, lastSeenAtUtc: nowIso })),
    };
  },

  updateSensor: async (
    sensorId: string,
    payload: { spaceId: string | null; displayName: string },
  ): Promise<Sensor> => {
    const sensor = sensors.find((s) => s.id === sensorId);
    if (!sensor) throw new Error('Sensor not found');
    sensor.spaceId = payload.spaceId;
    sensor.displayName = payload.displayName;
    return { ...sensor };
  },

  listCalibrations: async (sensorId: string): Promise<{ items: SensorCalibration[] }> => ({
    items: [...(calibrations[sensorId] ?? [])],
  }),

  createCalibration: async (
    sensorId: string,
    payload: { metricType: string; offsetValue: number; reason: string },
  ): Promise<SensorCalibration> => {
    const cal: SensorCalibration = {
      id: makeId('cal'),
      sensorId,
      metricType: payload.metricType,
      offsetValue: payload.offsetValue,
      reason: payload.reason,
      validFromUtc: new Date().toISOString(),
    };
    calibrations[sensorId] = [cal, ...(calibrations[sensorId] ?? [])];
    return cal;
  },

  listDashboards: async (): Promise<{ items: Dashboard[] }> => ({
    items: [...dashboards],
  }),

  saveDashboard: async (payload: {
    id?: string;
    name: string;
    isDefault: boolean;
    widgets: DashboardWidget[];
  }): Promise<Dashboard> => {
    const now = new Date().toISOString();
    const dash: Dashboard = {
      id: payload.id || makeId('dash'),
      name: payload.name,
      isDefault: payload.isDefault,
      widgets: payload.widgets,
      createdAtUtc: now,
      updatedAtUtc: now,
    };
    const idx = dashboards.findIndex((d) => d.id === dash.id);
    if (idx >= 0) {
      dashboards[idx] = dash;
    } else {
      dashboards.push(dash);
    }
    return dash;
  },

  deleteDashboard: async (dashboardId: string): Promise<void> => {
    const idx = dashboards.findIndex((d) => d.id === dashboardId);
    if (idx >= 0) dashboards.splice(idx, 1);
  },

  listComfortProfiles: async (): Promise<{ items: ComfortProfile[] }> => ({
    items: [...comfortProfiles],
  }),

  saveComfortProfile: async (payload: {
    spaceId: string;
    name: string;
    season: 'all' | 'summer' | 'winter' | 'transition';
    startTimeLocal: string;
    endTimeLocal: string;
    tempMinC: number;
    tempMaxC: number;
    priority: number;
    quietStartLocal?: string | null;
    quietEndLocal?: string | null;
  }): Promise<ComfortProfile> => {
    const profile: ComfortProfile = {
      id: makeId('prof'),
      spaceId: payload.spaceId,
      name: payload.name,
      season: payload.season,
      daysOfWeek: '1,2,3,4,5,6,7',
      startTimeLocal: payload.startTimeLocal,
      endTimeLocal: payload.endTimeLocal,
      priority: payload.priority,
      tempMinC: payload.tempMinC,
      tempMaxC: payload.tempMaxC,
      quietStartLocal: payload.quietStartLocal ?? null,
      quietEndLocal: payload.quietEndLocal ?? null,
      enabled: true,
    };
    comfortProfiles.unshift(profile);
    return profile;
  },

  deleteComfortProfile: async (profileId: string): Promise<void> => {
    const idx = comfortProfiles.findIndex((p) => p.id === profileId);
    if (idx >= 0) comfortProfiles.splice(idx, 1);
  },

  listSessions: async (): Promise<{ items: VentilationSession[] }> => ({
    items: [...sessions],
  }),

  startSession: async (spaceId: string, goal = 'cooling'): Promise<VentilationSession> => {
    const space = spaces.find((s) => s.id === spaceId);
    const startTempC = space ? currentCorrectedTemp(space, Date.now()).corrected : 22.0;
    const sess: VentilationSession = {
      id: makeId('sess'),
      spaceId,
      goal,
      source: 'manual',
      startedAtUtc: new Date().toISOString(),
      endedAtUtc: null,
      startTempC,
      targetTempC: 21.5,
      outcomeSummary: 'Active manual ventilation session',
      evidenceType: 'measured',
    };
    sessions.unshift(sess);
    return sess;
  },

  stopSession: async (sessionId: string): Promise<VentilationSession> => {
    const sess = sessions.find((s) => s.id === sessionId);
    if (!sess) throw new Error('Session not found');
    const space = spaces.find((s) => s.id === sess.spaceId);
    const endTempC = space ? round1(currentCorrectedTemp(space, Date.now()).corrected - 0.6) : 21.5;
    sess.endedAtUtc = new Date().toISOString();
    sess.endTempC = endTempC;
    sess.goalAchieved = true;
    sess.outcomeSummary = 'Manual ventilation session completed';
    return { ...sess };
  },

  listNotifications: async (): Promise<{ items: NotificationItem[] }> => ({
    items: [...notifications],
  }),

  markNotificationRead: async (notificationId: string): Promise<void> => {
    const item = notifications.find((n) => n.id === notificationId);
    if (item) {
      item.readAtUtc = new Date().toISOString();
    }
  },

  getWeather: async (): Promise<WeatherForecastSnapshot> => ({
    provider: 'none',
    status: 'unconfigured',
    fetchedAtUtc: null,
    currentTempC: null,
    currentRhPct: null,
    statusMessage: 'External weather provider not configured (set HESTIA_WEATHER_LAT and HESTIA_WEATHER_LON).',
  }),

  getSpaceAnalytics: async (spaceId: string): Promise<SpaceAnalytics> => {
    const nowMs = Date.now();
    const space = spaces.find((s) => s.id === spaceId) ?? spaces[0];
    const outdoor = spaces.find((s) => s.zoneType === 'outdoor');
    const current = currentCorrectedTemp(space, nowMs).corrected;
    const outdoorNow = outdoor ? currentCorrectedTemp(outdoor, nowMs).corrected : 17.6;

    const forecast = Array.from({ length: 12 }, (_, idx) => {
      const h = idx + 1;
      const tMs = nowMs + h * 3600_000;
      const outdoorPred = round1(outdoorNow - Math.sin((h / 12) * Math.PI) * 2.4);
      const indoorPred = round1(current + (space.zoneType === 'indoor' ? -0.05 * h : -0.15 * h));
      return {
        timeUtc: new Date(tMs).toISOString(),
        predictedTempC: indoorPred,
        uncertaintyC: round1(0.4 + h * 0.08),
        outdoorTempC: outdoorPred,
        evidenceType: 'forecast' as const,
      };
    });

    const expectedCoolingDeltaC = round1(Math.max(0.5, current - outdoorNow + 1.4));
    const optimalWindows =
      space.zoneType === 'indoor'
        ? [
            {
              startUtc: new Date(nowMs + 2 * 3600_000).toISOString(),
              endUtc: new Date(nowMs + 5 * 3600_000).toISOString(),
              expectedDeltaC: expectedCoolingDeltaC,
              summary: `Outdoor air forecast ${expectedCoolingDeltaC.toFixed(1)} °C cooler than indoors`,
              uncertainty: '±0.8 °C',
              evidenceType: 'forecast' as const,
            },
          ]
        : [];

    return {
      generatedAtUtc: new Date(nowMs).toISOString(),
      changeRateCPerHour: space.id === 'space-living' ? 0.12 : -0.04,
      trendDirection: space.id === 'space-living' ? 'rising' : 'stable',
      lowDataBasis: false,
      dataBasisNote: 'Derived from 72 hours (144 valid observations) using classical trend + diurnal profile.',
      anomalies: [],
      estimatedSessions: [],
      forecast,
      optimalWindows,
      weatherStatus: 'unconfigured',
    };
  },

  listMonthlyReports: async (): Promise<{ items: MonthlyReport[] }> => ({
    items: [...monthlyReports],
  }),

  generateMonthlyReport: async (year?: number, month?: number): Promise<MonthlyReport> => {
    const now = new Date();
    const prev = new Date(Date.UTC(now.getUTCFullYear(), now.getUTCMonth() - 1, 1));
    const targetYear = year ?? prev.getUTCFullYear();
    const targetMonth = month ?? prev.getUTCMonth() + 1;
    const existing = monthlyReports.find((r) => r.year === targetYear && r.month === targetMonth);
    if (existing) return existing;
    const report = buildMonthlyReport(targetYear, targetMonth);
    monthlyReports.unshift(report);
    return report;
  },

  getSentinelStatus: async (): Promise<SentinelForwarderStatus> => ({
    enabled: false,
    adapter: 'persephone_sentinel_v1',
    endpointConfigured: false,
    sourceSystem: 'hestias_harmony',
    queuedReadings: 0,
    sentBatches: 0,
    failedBatches: 0,
    droppedReadings: 0,
    skippedUnsupported: 0,
    accepted: 0,
    duplicates: 0,
    ignored: 0,
    conflicts: 0,
    rejected: 0,
    unknownSensors: 0,
    lastSuccessAtUtc: null,
  }),

  updateSensorForwarding: async (
    sensorId: string,
    payload: { sentinelForwardEnabled: boolean; sentinelExternalDeviceId?: string | null },
  ): Promise<Sensor> => {
    const sensor = sensors.find((s) => s.id === sensorId);
    if (!sensor) throw new Error('Sensor not found');
    sensor.sentinelForwardEnabled = payload.sentinelForwardEnabled;
    sensor.sentinelExternalDeviceId = payload.sentinelExternalDeviceId ?? null;
    return { ...sensor };
  },

  downloadCSV: async (spaceIds: string[], range: '24h' | '7d' | '30d'): Promise<void> => {
    const sanitizeCsvCell = (raw: string | number): string => {
      let val = String(raw);
      if (/^[=+\-@\t\r]/.test(val.trimStart())) {
        val = `'${val}`;
      }
      return `"${val.replaceAll('"', '""')}"`;
    };
    const history = await demoBackend.getHistory(spaceIds, range);
    const rows = ['space_id,space_name,zone_type,observed_at_utc,value_c,raw_value_c,quality_status'];
    for (const s of history.series) {
      for (const p of s.points) {
        rows.push(
          [
            sanitizeCsvCell(s.spaceId),
            sanitizeCsvCell(s.spaceName),
            sanitizeCsvCell(s.zoneType),
            sanitizeCsvCell(p.observedAtUtc),
            sanitizeCsvCell(p.value),
            sanitizeCsvCell(p.rawValue),
            sanitizeCsvCell(p.qualityStatus),
          ].join(','),
        );
      }
    }
    const blob = new Blob([`${rows.join('\r\n')}\r\n`], { type: 'text/csv;charset=utf-8' });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = `hestia-climate-${range}.csv`;
    document.body.appendChild(a);
    a.click();
    a.remove();
    URL.revokeObjectURL(url);
  },
};
