import { FormEvent, useCallback, useEffect, useState } from 'react';
import { apiClient } from '../api/client';
import { useI18n } from '../i18n/I18nContext';
import { localizeSeason, localizeSpaceName } from '../i18n/localizeBackend';
import type { ComfortProfile, SpaceOverview } from '../types/climate';

interface ComfortProfilePanelProps {
  spaces: SpaceOverview[];
  isAdmin: boolean;
  onUpdated: () => void;
}

export function ComfortProfilePanel({ spaces, isAdmin, onUpdated }: ComfortProfilePanelProps) {
  const { lang, t } = useI18n();
  const indoorSpaces = spaces.filter((s) => s.zoneType === 'indoor');
  const [profiles, setProfiles] = useState<ComfortProfile[]>([]);
  const [spaceId, setSpaceId] = useState(indoorSpaces[0]?.id ?? '');
  const [name, setName] = useState('');
  const [season, setSeason] = useState<'all' | 'summer' | 'winter' | 'transition'>('all');
  const [startTime, setStartTime] = useState('00:00');
  const [endTime, setEndTime] = useState('23:59');
  const [tempMin, setTempMin] = useState('19.0');
  const [tempMax, setTempMax] = useState('22.5');
  const [quietStart, setQuietStart] = useState('22:00');
  const [quietEnd, setQuietEnd] = useState('07:00');
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const load = useCallback(async () => {
    try {
      const res = await apiClient.listComfortProfiles();
      setProfiles(res.items);
    } catch {
      // Ignore
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load, spaces]);

  useEffect(() => {
    if (indoorSpaces.length === 0) {
      setSpaceId('');
    } else if (!indoorSpaces.some((s) => s.id === spaceId)) {
      setSpaceId(indoorSpaces[0].id);
    }
  }, [spaceId, indoorSpaces]);

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    if (!spaceId || !name.trim() || saving) return;
    setSaving(true);
    setError(null);
    try {
      await apiClient.saveComfortProfile({
        spaceId,
        name: name.trim(),
        season,
        startTimeLocal: startTime,
        endTimeLocal: endTime,
        tempMinC: Number(tempMin),
        tempMaxC: Number(tempMax),
        priority: 10,
        quietStartLocal: quietStart || null,
        quietEndLocal: quietEnd || null,
      });
      setName('');
      await load();
      onUpdated();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to save comfort profile');
    } finally {
      setSaving(false);
    }
  }

  async function handleDelete(id: string) {
    setError(null);
    try {
      await apiClient.deleteComfortProfile(id);
      await load();
      onUpdated();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to delete comfort profile');
    }
  }

  const spaceNameById = new Map(spaces.map((s) => [s.id, s.name]));

  return (
    <section className="card" aria-label={t.comfortProfilesTitle}>
      <h2 style={{ margin: '0 0 0.25rem', fontSize: '1.1rem' }}>{t.comfortProfilesTitle}</h2>
      <p style={{ margin: '0 0 0.85rem', fontSize: '0.82rem', color: 'var(--text-secondary)' }}>
        {t.comfortProfilesSubtitle}
      </p>

      {error && (
        <div className="error-banner" role="alert" style={{ marginBottom: '0.85rem' }}>
          <span>{error}</span>
          <button type="button" className="btn btn-chip" onClick={() => setError(null)}>
            {t.dismiss}
          </button>
        </div>
      )}

      {isAdmin && indoorSpaces.length > 0 && (
        <form onSubmit={handleSubmit} className="form-inline" style={{ marginBottom: '1rem' }}>
          <div className="field" style={{ flex: '1 1 150px' }}>
            <label htmlFor="cp-space">{t.indoorSpaceLabel}</label>
            <select id="cp-space" value={spaceId} onChange={(e) => setSpaceId(e.target.value)}>
              {indoorSpaces.map((sp) => (
                <option key={sp.id} value={sp.id}>
                  {localizeSpaceName(sp.name, lang)}
                </option>
              ))}
            </select>
          </div>
          <div className="field" style={{ flex: '1 1 160px' }}>
            <label htmlFor="cp-name">{t.profileNameLabel}</label>
            <input
              id="cp-name"
              placeholder={t.profileNamePlaceholder}
              value={name}
              onChange={(e) => setName(e.target.value)}
              required
            />
          </div>
          <div className="field" style={{ flex: '0 1 120px' }}>
            <label htmlFor="cp-season">{t.seasonLabel}</label>
            <select
              id="cp-season"
              value={season}
              onChange={(e) => setSeason(e.target.value as 'all' | 'summer' | 'winter' | 'transition')}
            >
              <option value="all">{t.seasonAll}</option>
              <option value="summer">{t.seasonSummer}</option>
              <option value="winter">{t.seasonWinter}</option>
              <option value="transition">{t.seasonTransition}</option>
            </select>
          </div>
          <div className="field" style={{ flex: '0 1 90px' }}>
            <label htmlFor="cp-min">{t.minTempLabel}</label>
            <input id="cp-min" type="number" step="0.5" value={tempMin} onChange={(e) => setTempMin(e.target.value)} />
          </div>
          <div className="field" style={{ flex: '0 1 90px' }}>
            <label htmlFor="cp-max">{t.maxTempLabel}</label>
            <input id="cp-max" type="number" step="0.5" value={tempMax} onChange={(e) => setTempMax(e.target.value)} />
          </div>
          <div className="field" style={{ flex: '0 1 95px' }}>
            <label htmlFor="cp-start">{t.fromLabel}</label>
            <input id="cp-start" type="time" value={startTime} onChange={(e) => setStartTime(e.target.value)} />
          </div>
          <div className="field" style={{ flex: '0 1 95px' }}>
            <label htmlFor="cp-end">{t.toLabel}</label>
            <input id="cp-end" type="time" value={endTime} onChange={(e) => setEndTime(e.target.value)} />
          </div>
          <div className="field" style={{ flex: '0 1 95px' }}>
            <label htmlFor="cp-qstart">{t.quietFromLabel}</label>
            <input id="cp-qstart" type="time" value={quietStart} onChange={(e) => setQuietStart(e.target.value)} />
          </div>
          <div className="field" style={{ flex: '0 1 95px' }}>
            <label htmlFor="cp-qend">{t.quietToLabel}</label>
            <input id="cp-qend" type="time" value={quietEnd} onChange={(e) => setQuietEnd(e.target.value)} />
          </div>
          <button type="submit" className="btn btn-primary" disabled={saving}>
            {saving ? t.saving : t.saveProfile}
          </button>
        </form>
      )}

      {profiles.length === 0 ? (
        <p className="summary-label">{t.noCustomProfiles}</p>
      ) : (
        <div className="chart-stats-grid" style={{ marginTop: 0 }}>
          {profiles.map((p) => (
            <div key={p.id} className="stat-tile">
              <div className="meta-row">
                <strong style={{ color: 'var(--text-primary)' }}>
                  {localizeSpaceName(spaceNameById.get(p.spaceId) ?? 'Space', lang)} — {p.name}
                </strong>
                <span className="badge badge-subtle">{localizeSeason(p.season, lang)}</span>
              </div>
              <div className="meta-row" style={{ marginTop: '0.3rem' }}>
                <span>
                  {t.targetLabel}: <strong>{p.tempMinC.toFixed(1)}–{p.tempMaxC.toFixed(1)} °C</strong> ({p.startTimeLocal}–{p.endTimeLocal})
                </span>
                {isAdmin && (
                  <button type="button" className="btn btn-chip" onClick={() => void handleDelete(p.id)}>
                    {t.delete}
                  </button>
                )}
              </div>
            </div>
          ))}
        </div>
      )}
    </section>
  );
}
