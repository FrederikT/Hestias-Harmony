import { FormEvent, useState } from 'react';
import { apiClient, setStoredKioskToken } from '../api/client';
import { useI18n } from '../i18n/I18nContext';
import type { Principal } from '../types/climate';
import { ThemeIconButton } from './ThemeIconButton';

interface LoginViewProps {
  theme: 'light' | 'dark';
  onToggleTheme: () => void;
  onAuthenticated: (principal: Principal) => void;
}

export function LoginView({ theme, onToggleTheme, onAuthenticated }: LoginViewProps) {
  const { lang, toggleLang, t } = useI18n();
  const [mode, setMode] = useState<'account' | 'kiosk'>('account');
  const [username, setUsername] = useState('admin');
  const [password, setPassword] = useState('');
  const [kioskToken, setKioskToken] = useState('');
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  async function handleAccountLogin(e: FormEvent) {
    e.preventDefault();
    setError(null);
    setSubmitting(true);
    try {
      setStoredKioskToken('');
      await apiClient.login(username.trim(), password);
      const principal = await apiClient.getMe();
      onAuthenticated(principal);
    } catch (err) {
      setError(err instanceof Error ? err.message : t.signInFailed);
    } finally {
      setSubmitting(false);
    }
  }

  async function handleKioskConnect(e: FormEvent) {
    e.preventDefault();
    setError(null);
    setSubmitting(true);
    try {
      setStoredKioskToken(kioskToken.trim());
      const principal = await apiClient.getMe();
      onAuthenticated(principal);
    } catch (err) {
      setStoredKioskToken('');
      setError(err instanceof Error ? err.message : t.invalidKioskToken);
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <main className="login-wrapper">
      <section className="card login-card" aria-labelledby="login-heading">
        <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'flex-start', gap: '0.75rem' }}>
          <div style={{ display: 'flex', alignItems: 'center', gap: '0.85rem' }}>
            <img
              src={`${import.meta.env.BASE_URL}logo.png`}
              alt="Hestia's Harmony"
              width={52}
              height={52}
              style={{ borderRadius: '50%', flexShrink: 0 }}
            />
            <div>
              <h1 id="login-heading" style={{ margin: 0, fontSize: '1.4rem' }}>
                Hestia&apos;s Harmony
              </h1>
              <p style={{ margin: '0.25rem 0 0', color: 'var(--text-secondary)', fontSize: '0.9rem' }}>
                {t.tagline}
              </p>
            </div>
          </div>
          <div style={{ display: 'flex', alignItems: 'center', gap: '0.3rem', flexShrink: 0 }}>
            <button
              type="button"
              className="hh-lang-btn"
              onClick={toggleLang}
              aria-label={t.switchLanguageLabel}
              title={t.switchLanguageLabel}
            >
              {lang.toUpperCase()}
            </button>
            <ThemeIconButton theme={theme} onToggle={onToggleTheme} />
          </div>
        </div>

        <div className="chip-group" role="group" aria-label="Authentication mode">
          <button
            type="button"
            aria-pressed={mode === 'account'}
            className={`btn btn-chip ${mode === 'account' ? 'active' : ''}`}
            onClick={() => {
              setMode('account');
              setError(null);
            }}
          >
            {t.householdAccount}
          </button>
          <button
            type="button"
            aria-pressed={mode === 'kiosk'}
            className={`btn btn-chip ${mode === 'kiosk' ? 'active' : ''}`}
            onClick={() => {
              setMode('kiosk');
              setError(null);
            }}
          >
            {t.readOnlyWallDisplay}
          </button>
        </div>

        {error && (
          <div className="error-banner" role="alert">
            <span>{error}</span>
          </div>
        )}

        {mode === 'account' ? (
          <form onSubmit={handleAccountLogin} style={{ display: 'flex', flexDirection: 'column', gap: '0.85rem' }}>
            <div className="field">
              <label htmlFor="username">{t.username}</label>
              <input
                id="username"
                name="username"
                autoComplete="username"
                required
                value={username}
                onChange={(e) => setUsername(e.target.value)}
              />
            </div>
            <div className="field">
              <label htmlFor="password">{t.password}</label>
              <input
                id="password"
                name="password"
                type="password"
                autoComplete="current-password"
                required
                value={password}
                onChange={(e) => setPassword(e.target.value)}
              />
            </div>
            <button type="submit" className="btn btn-primary" disabled={submitting}>
              {submitting ? t.signingIn : t.signIn}
            </button>
          </form>
        ) : (
          <form onSubmit={handleKioskConnect} style={{ display: 'flex', flexDirection: 'column', gap: '0.85rem' }}>
            <div className="field">
              <label htmlFor="kiosk-token">{t.kioskDisplayToken}</label>
              <input
                id="kiosk-token"
                name="kioskToken"
                type="password"
                placeholder="htk_..."
                required
                value={kioskToken}
                onChange={(e) => setKioskToken(e.target.value)}
              />
            </div>
            <button type="submit" className="btn btn-primary" disabled={submitting}>
              {submitting ? t.connecting : t.connectDisplay}
            </button>
          </form>
        )}
      </section>
    </main>
  );
}
