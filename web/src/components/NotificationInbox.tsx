import { useCallback, useEffect, useState } from 'react';
import { apiClient } from '../api/client';
import type { NotificationItem } from '../types/climate';

export function NotificationInbox() {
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
    <section className="card" aria-label="Notification history">
      <div className="chart-controls" style={{ marginBottom: '0.65rem' }}>
        <div style={{ display: 'flex', alignItems: 'center', gap: '0.5rem' }}>
          <h2 style={{ margin: 0, fontSize: '1.1rem' }}>Notifications &amp; Alerts</h2>
          {unreadCount > 0 && <span className="badge badge-warn">{unreadCount} unread</span>}
        </div>
        <button type="button" className="btn btn-chip" onClick={() => void load()}>
          Refresh
        </button>
      </div>

      {items.length === 0 ? (
        <p className="summary-label">No alerts recorded yet. Dismissed push alerts remain archived here.</p>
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
                <strong style={{ color: 'var(--text-primary)' }}>{n.title}</strong>
                <div style={{ display: 'flex', gap: '0.35rem', alignItems: 'center' }}>
                  <span className="badge badge-subtle">{n.evidenceType}</span>
                  <span>{new Date(n.createdAtUtc).toLocaleTimeString()}</span>
                  {!n.readAtUtc && (
                    <button
                      type="button"
                      className="btn btn-chip"
                      onClick={() => void handleMarkRead(n.id)}
                    >
                      Mark read
                    </button>
                  )}
                </div>
              </div>
              <p style={{ margin: '0.2rem 0', fontSize: '0.85rem' }}>{n.body}</p>
              {n.recommendedAction && (
                <span className="badge badge-accent">Action: {n.recommendedAction}</span>
              )}
            </div>
          ))}
        </div>
      )}
    </section>
  );
}
