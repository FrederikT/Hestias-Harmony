export type ZoneType = 'indoor' | 'sheltered_outdoor' | 'outdoor';
export type EvidenceType = 'measured' | 'derived' | 'estimated' | 'forecast';
export type QualityStatus = 'ok' | 'out_of_range' | 'spike' | 'stale' | 'sensor_conflict';
export type SpaceStatus = 'online' | 'stale' | 'offline' | 'no_data';

export interface Principal {
  type: 'user' | 'kiosk';
  id: string;
  username: string;
  role: 'admin' | 'user' | 'kiosk';
  defaultDashboardId?: string | null;
}

export interface MetricReadingView {
  metricType: string;
  value: number;
  rawValue: number;
  unit: string;
  observedAtUtc: string;
  evidenceType: EvidenceType;
  qualityStatus: QualityStatus;
}

export interface SpaceOverview {
  id: string;
  name: string;
  zoneType: ZoneType;
  groupName?: string | null;
  outdoorReferenceSpaceId?: string | null;
  capabilities: string[];
  status: SpaceStatus;
  latestReadings: MetricReadingView[];
  temperatureDeltaVsOutdoorC?: number | null;
  advisorySummary?: string | null;
  advisoryEvidenceType?: EvidenceType | null;
  comfort?: ComfortEvaluation | null;
  ventilation?: VentilationRecommendation | null;
  activeSession?: VentilationSession | null;
}

export interface ComfortSubState {
  metricType: string;
  state: string;
  explanation: string;
  evidenceType: EvidenceType;
}

export interface ComfortEvaluation {
  activeProfileId?: string | null;
  activeProfileName: string;
  targetTempMinC: number;
  targetTempMaxC: number;
  subStates: ComfortSubState[];
  evidenceType: EvidenceType;
}

export interface DehumidificationResult {
  indoorAbsHumidityGm3: number;
  outdoorAbsHumidityGm3: number;
  deltaGm3: number;
  indoorDewPointC: number;
  outdoorDewPointC: number;
  beneficial: boolean;
  explanation: string;
}

export interface VentilationRecommendation {
  action: 'ventilate_now' | 'avoid_ventilation' | 'stop_ventilation' | 'monitor';
  goals: string[];
  priority: number;
  reasons: string[];
  conflicts?: string[];
  evidenceType: EvidenceType;
  psychrometrics?: DehumidificationResult | null;
}

export interface VentilationSession {
  id: string;
  spaceId: string;
  goal: string;
  source: 'manual' | 'estimated';
  startedAtUtc: string;
  endedAtUtc?: string | null;
  startTempC?: number | null;
  endTempC?: number | null;
  targetTempC?: number | null;
  goalAchieved?: boolean | null;
  outcomeSummary: string;
  evidenceType: EvidenceType;
}

export interface ComfortProfile {
  id: string;
  spaceId: string;
  name: string;
  season: 'all' | 'summer' | 'winter' | 'transition';
  daysOfWeek: string;
  startTimeLocal: string;
  endTimeLocal: string;
  priority: number;
  tempMinC: number;
  tempMaxC: number;
  quietStartLocal?: string | null;
  quietEndLocal?: string | null;
  enabled: boolean;
}

export interface NotificationItem {
  id: string;
  spaceId?: string | null;
  category: string;
  severity: 'info' | 'warning' | 'urgent';
  title: string;
  body: string;
  reason: string;
  recommendedAction: string;
  evidenceType: EvidenceType;
  readAtUtc?: string | null;
  createdAtUtc: string;
}

export interface WeatherForecastSnapshot {
  provider: string;
  status: 'ok' | 'stale' | 'unavailable' | 'unconfigured';
  fetchedAtUtc?: string | null;
  currentTempC?: number | null;
  currentRhPct?: number | null;
  statusMessage?: string;
}

export interface ForecastPoint {
  timeUtc: string;
  predictedTempC: number;
  uncertaintyC: number;
  outdoorTempC?: number | null;
  evidenceType: EvidenceType;
}

export interface VentilationWindow {
  startUtc: string;
  endUtc: string;
  expectedDeltaC: number;
  summary: string;
  uncertainty: string;
  evidenceType: EvidenceType;
}

export interface SpaceAnalytics {
  generatedAtUtc: string;
  changeRateCPerHour?: number | null;
  trendDirection: string;
  lowDataBasis: boolean;
  dataBasisNote: string;
  anomalies: { observedAtUtc: string; value: number; reason: string; evidenceType: EvidenceType }[];
  estimatedSessions: {
    startedAtUtc: string;
    endedAtUtc: string;
    tempDropC: number;
    confidencePct: number;
    disclaimer: string;
    evidenceType: EvidenceType;
  }[];
  forecast: ForecastPoint[];
  optimalWindows: VentilationWindow[];
  weatherStatus: string;
}

export interface MonthlySpaceReport {
  spaceId: string;
  spaceName: string;
  zoneType: ZoneType;
  minTempC?: number | null;
  maxTempC?: number | null;
  timeWeightedAvgC?: number | null;
  sampleCount: number;
  dataIncomplete: boolean;
  missingMetrics: string[];
  sessionCount: number;
  achievedSessions: number;
}

export interface MonthlyReport {
  id: string;
  year: number;
  month: number;
  timezone: string;
  createdAtUtc: string;
  payload: {
    indoorAverageTempC?: number | null;
    indoorMinTempC?: number | null;
    indoorMaxTempC?: number | null;
    prevMonthIndoorAvgDeltaC?: number | null;
    totalVentilationSessions: number;
    spaces: MonthlySpaceReport[];
    evidenceType: EvidenceType;
    notes: string[];
  };
}

export interface IndoorSummary {
  includedSpaceCount: number;
  averageTemperatureC?: number | null;
  minTemperatureC?: number | null;
  maxTemperatureC?: number | null;
  evidenceType: EvidenceType;
  dataIncomplete: boolean;
}

export interface HouseOverview {
  generatedAtUtc: string;
  syntheticDemoMode: boolean;
  indoorSummary: IndoorSummary;
  spaces: SpaceOverview[];
}

export interface TimeSeriesPoint {
  observedAtUtc: string;
  value: number;
  rawValue: number;
  qualityStatus: QualityStatus;
}

export interface HistoryStats {
  min?: number | null;
  max?: number | null;
  timeWeightedAvg?: number | null;
  sampleCount: number;
  dataIncomplete: boolean;
}

export interface HistorySeries {
  spaceId: string;
  spaceName: string;
  zoneType: ZoneType;
  unit: string;
  points: TimeSeriesPoint[];
  stats: HistoryStats;
}

export interface HistoryResponse {
  metric: string;
  fromUtc: string;
  toUtc: string;
  series: HistorySeries[];
}

export interface Sensor {
  id: string;
  spaceId?: string | null;
  sourceSystem: string;
  externalDeviceId: string;
  displayName: string;
  batteryPercent?: number | null;
  availability: string;
  lastSeenAtUtc?: string | null;
  sentinelForwardEnabled?: boolean;
  sentinelExternalDeviceId?: string | null;
  createdAtUtc: string;
}

export interface SentinelForwarderStatus {
  enabled: boolean;
  adapter: string;
  endpointConfigured: boolean;
  sourceSystem?: string;
  queuedReadings: number;
  sentBatches: number;
  failedBatches: number;
  droppedReadings: number;
  skippedUnsupported: number;
  accepted: number;
  duplicates: number;
  ignored: number;
  conflicts: number;
  rejected: number;
  unknownSensors: number;
  lastSuccessAtUtc?: string | null;
  lastError?: string;
}

export interface SensorCalibration {
  id: string;
  sensorId: string;
  metricType: string;
  offsetValue: number;
  reason: string;
  validFromUtc: string;
}

export type WidgetType = 'indoor_summary' | 'spaces_grid' | 'history_comparison' | 'sensor_health';

export interface DashboardWidget {
  id: string;
  type: WidgetType;
  title: string;
  spaceIds?: string[];
  range?: string;
}

export interface Dashboard {
  id: string;
  name: string;
  isDefault: boolean;
  widgets: DashboardWidget[];
  createdAtUtc: string;
  updatedAtUtc: string;
}
