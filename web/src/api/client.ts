import type {
  ComfortProfile,
  Dashboard,
  DashboardWidget,
  HistoryResponse,
  HouseOverview,
  MonthlyReport,
  NotificationItem,
  Principal,
  Sensor,
  SensorCalibration,
  SentinelForwarderStatus,
  SpaceAnalytics,
  VentilationSession,
  WeatherForecastSnapshot,
  ZoneType,
} from '../types/climate';

import { demoBackend } from './demoBackend';

export const IS_STATIC_DEMO = import.meta.env.VITE_DEMO_MODE === 'true';

const KIOSK_STORAGE_KEY = 'hestia_kiosk_token';

export function getStoredKioskToken(): string {
  return window.sessionStorage.getItem(KIOSK_STORAGE_KEY) ?? '';
}

export function setStoredKioskToken(token: string): void {
  if (token) {
    window.sessionStorage.setItem(KIOSK_STORAGE_KEY, token);
  } else {
    window.sessionStorage.removeItem(KIOSK_STORAGE_KEY);
  }
}

async function apiFetch<T>(path: string, init: RequestInit = {}): Promise<T> {
  const headers = new Headers(init.headers);
  if (!headers.has('Content-Type') && init.body) {
    headers.set('Content-Type', 'application/json');
  }
  const kioskToken = getStoredKioskToken();
  if (kioskToken) {
    headers.set('X-Kiosk-Token', kioskToken);
  }

  const res = await fetch(path, {
    ...init,
    headers,
    // Never send ambient session cookies when authenticating as a read-only kiosk display.
    credentials: kioskToken ? 'omit' : 'include',
  });

  if (res.status === 204) {
    return undefined as T;
  }

  if (!res.ok) {
    const body = await res.json().catch(() => ({ error: res.statusText }));
    throw new Error(body.error || `Request failed (${res.status})`);
  }
  return (await res.json()) as T;
}

const httpApiClient = {
  getMe: () => apiFetch<Principal>('/api/v1/auth/me'),
  login: (username: string, password: string) =>
    apiFetch<Principal>('/api/v1/auth/login', {
      method: 'POST',
      body: JSON.stringify({ username, password }),
    }),
  logout: () => apiFetch<void>('/api/v1/auth/logout', { method: 'POST' }),
  getOverview: () => apiFetch<HouseOverview>('/api/v1/overview'),
  getHistory: (spaceIds: string[], range: '24h' | '7d' | '30d') => {
    const params = new URLSearchParams({
      spaceIds: spaceIds.join(','),
      metric: 'temperature',
      range,
    });
    return apiFetch<HistoryResponse>(`/api/v1/history?${params.toString()}`);
  },
  createSpace: (payload: {
    name: string;
    zoneType: ZoneType;
    outdoorReferenceSpaceId?: string | null;
  }) =>
    apiFetch('/api/v1/spaces', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  deleteSpace: (spaceId: string) =>
    apiFetch<void>(`/api/v1/spaces/${encodeURIComponent(spaceId)}`, {
      method: 'DELETE',
    }),
  listSensors: () => apiFetch<{ items: Sensor[] }>('/api/v1/sensors'),
  updateSensor: (sensorId: string, payload: { spaceId: string | null; displayName: string }) =>
    apiFetch<Sensor>(`/api/v1/sensors/${encodeURIComponent(sensorId)}`, {
      method: 'PATCH',
      body: JSON.stringify(payload),
    }),
  listCalibrations: (sensorId: string) =>
    apiFetch<{ items: SensorCalibration[] }>(
      `/api/v1/sensors/${encodeURIComponent(sensorId)}/calibrations`
    ),
  createCalibration: (
    sensorId: string,
    payload: { metricType: string; offsetValue: number; reason: string }
  ) =>
    apiFetch<SensorCalibration>(
      `/api/v1/sensors/${encodeURIComponent(sensorId)}/calibrations`,
      {
        method: 'POST',
        body: JSON.stringify(payload),
      }
    ),
  listDashboards: () => apiFetch<{ items: Dashboard[] }>('/api/v1/dashboards'),
  saveDashboard: (payload: {
    id?: string;
    name: string;
    isDefault: boolean;
    widgets: DashboardWidget[];
  }) =>
    apiFetch<Dashboard>('/api/v1/dashboards', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  deleteDashboard: (dashboardId: string) =>
    apiFetch<void>(`/api/v1/dashboards/${encodeURIComponent(dashboardId)}`, {
      method: 'DELETE',
    }),
  listComfortProfiles: () => apiFetch<{ items: ComfortProfile[] }>('/api/v1/comfort-profiles'),
  saveComfortProfile: (payload: {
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
  }) =>
    apiFetch<ComfortProfile>('/api/v1/comfort-profiles', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  deleteComfortProfile: (profileId: string) =>
    apiFetch<void>(`/api/v1/comfort-profiles/${encodeURIComponent(profileId)}`, {
      method: 'DELETE',
    }),
  listSessions: () => apiFetch<{ items: VentilationSession[] }>('/api/v1/sessions'),
  startSession: (spaceId: string, goal = 'cooling') =>
    apiFetch<VentilationSession>('/api/v1/sessions/start', {
      method: 'POST',
      body: JSON.stringify({ spaceId, goal }),
    }),
  stopSession: (sessionId: string) =>
    apiFetch<VentilationSession>(`/api/v1/sessions/${encodeURIComponent(sessionId)}/stop`, {
      method: 'POST',
    }),
  listNotifications: () => apiFetch<{ items: NotificationItem[] }>('/api/v1/notifications'),
  markNotificationRead: (notificationId: string) =>
    apiFetch<void>(`/api/v1/notifications/${encodeURIComponent(notificationId)}/read`, {
      method: 'POST',
    }),
  getWeather: () => apiFetch<WeatherForecastSnapshot>('/api/v1/weather'),
  getSpaceAnalytics: (spaceId: string) =>
    apiFetch<SpaceAnalytics>(`/api/v1/spaces/${encodeURIComponent(spaceId)}/analytics`),
  listMonthlyReports: () => apiFetch<{ items: MonthlyReport[] }>('/api/v1/reports/monthly'),
  generateMonthlyReport: (year?: number, month?: number) =>
    apiFetch<MonthlyReport>('/api/v1/reports/monthly/generate', {
      method: 'POST',
      body: JSON.stringify(year && month ? { year, month } : {}),
    }),
  getSentinelStatus: () => apiFetch<SentinelForwarderStatus>('/api/v1/integrations/sentinel/status'),
  updateSensorForwarding: (
    sensorId: string,
    payload: { sentinelForwardEnabled: boolean; sentinelExternalDeviceId?: string | null },
  ) =>
    apiFetch<Sensor>(`/api/v1/sensors/${encodeURIComponent(sensorId)}/forwarding`, {
      method: 'PUT',
      body: JSON.stringify(payload),
    }),
  downloadCSV: async (spaceIds: string[], range: '24h' | '7d' | '30d'): Promise<void> => {
    const params = new URLSearchParams({
      spaceIds: spaceIds.join(','),
      metric: 'temperature',
      range,
    });
    const headers = new Headers();
    const kioskToken = getStoredKioskToken();
    if (kioskToken) {
      headers.set('X-Kiosk-Token', kioskToken);
    }
    const res = await fetch(`/api/v1/export/csv?${params.toString()}`, {
      headers,
      credentials: kioskToken ? 'omit' : 'include',
    });
    if (!res.ok) {
      throw new Error(`CSV export failed (${res.status})`);
    }
    const blob = await res.blob();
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

export const apiClient: typeof httpApiClient = IS_STATIC_DEMO ? demoBackend : httpApiClient;
