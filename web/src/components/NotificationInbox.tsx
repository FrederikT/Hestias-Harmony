import { useCallback, useEffect, useState } from 'react';
import { apiClient } from '../api/client';
import { useI18n } from '../i18n/I18nContext';
import { localizeBackendText, localizeRecommendedAction } from '../i18n/localizeBackend';
import type { NotificationItem } from '../types/climate';

export function NotificationInbox() {
  const { lang, t } = useI18n();
  const [items, setItems] = useState<NotificationItem[]>([]);

  const load = useCallback(async () => {
    try {
      const res = await apiClient.listNotifications();
      setItems(res.items);
    } catch {
      // Non-fatal
    }
  }, []);

  useEffect(() => {
    void load();
    const id = window.setInterval(() => void load(), 30000);
    return () => window.clearInterval(id);
  }, [load]);

  async function handleMarkRead(id: string) {
    try {
      await apiClient.markNotificationRead(id);
      await load();
    } catch {
      // Ignore
    }
  }

  const unreadCount = items.filter((n) => !n.readAtUtc).length;

  return (
    <section className="card" aria-label={t.notificationsTitle}>
      <div className="chart-controls" style={{ marginBottom: '0.65rem' }}>
        <div style={{ display: 'flex', alignItems: 'center', gap: '0.5rem' }}>
          <h2 style={{ margin: 0, fontSize: '1.1rem' }}>{t.notificationsTitle}</h2>
          {unreadCount > 0 && <span className="badge badge-warn">{t.unreadCount(unreadCount)}</span>}
        </div>
        <button type="button" className="btn btn-chip" onClick={() => void load()}>
          {t.refresh}
        </button>
      </div>

      {items.length === 0 ? (
        <p className="summary-label">{t.noAlertsYet}</p>
      ) : (
        <div style={{ display: 'flex', flexDirection: 'column', gap: '0.6rem' }}>
          {items.slice(0, 10).map((n) => (
            <div
              key={n.id}
              className="stat-tile"
              style={{
                borderLeft: n.readAtUtc ? '3px solid var(--border-subtle)' : '3px solid var(--accent)',
              }}
            >
              <div className="meta-row" style={{ marginBottom: '0.2rem' }}>
                <strong style={{ color: 'var(--text-primary)' }}>{localizeBackendText(n.title, lang)}</strong>
                <div style={{ display: 'flex', gap: '0.35rem', alignItems: 'center' }}>
                  <span className="badge badge-subtle">
                    {t.evidence[n.evidenceType] ?? n.evidenceType}
                  </span>
                  <span>{new Date(n.createdAtUtc).toLocaleTimeString(t.locale)}</span>
                  {!n.readAtUtc && (
                    <button
                      type="button"
                      className="btn btn-chip"
                      onClick={() => void handleMarkRead(n.id)}
                    >
                      {t.markRead}
                    </button>
                  )}
                </div>
              </div>
              <p style={{ margin: '0.2rem 0', fontSize: '0.85rem' }}>{localizeBackendText(n.body, lang)}</p>
              {n.recommendedAction && (
                <span className="badge badge-accent">
                  {t.actionLabel}: {localizeRecommendedAction(n.recommendedAction, lang)}
                </span>
              )}
            </div>
          ))}
        </div>
      )}
    </section>
  );
}
