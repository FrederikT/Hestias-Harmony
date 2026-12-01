import { fireEvent, render, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { ThemeIconButton } from '../components/ThemeIconButton';
import { I18nProvider, useI18n } from './I18nContext';

function LangProbe() {
  const { lang, toggleLang, t } = useI18n();
  return (
    <div>
      <span data-testid="zone-indoor">{t.zone.indoor}</span>
      <button type="button" onClick={toggleLang}>
        {lang.toUpperCase()}
      </button>
      <ThemeIconButton theme="dark" onToggle={vi.fn()} />
    </div>
  );
}

describe('I18nProvider & ThemeIconButton', () => {
  it('defaults to German (de), switches to English (en), and renders icon-only theme button', () => {
    window.localStorage?.removeItem?.('hestia_lang');
    render(
      <I18nProvider>
        <LangProbe />
      </I18nProvider>
    );

    expect(screen.getByTestId('zone-indoor')).toHaveTextContent('Innenraum');
    const themeBtnDE = screen.getByRole('button', { name: 'Zum hellen Design wechseln' });
    expect(themeBtnDE.textContent?.trim()).toBe('');

    fireEvent.click(screen.getByRole('button', { name: 'DE' }));
    expect(screen.getByTestId('zone-indoor')).toHaveTextContent('Indoor');
    const themeBtnEN = screen.getByRole('button', { name: 'Switch to Light Mode' });
    expect(themeBtnEN.textContent?.trim()).toBe('');
  });
});
