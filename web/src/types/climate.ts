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
