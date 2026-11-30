import type { HistoryResponse, HouseOverview, Principal, ZoneType } from '../types/climate';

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

export const apiClient = {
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
};
