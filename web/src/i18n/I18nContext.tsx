import { createContext, ReactNode, useContext, useEffect, useState } from 'react';
import { Language, Translations, translations } from './translations';

const LANG_STORAGE_KEY = 'hestia_lang';

interface I18nContextValue {
  lang: Language;
  setLang: (lang: Language) => void;
  toggleLang: () => void;
  t: Translations;
}

// Standalone fallback defaults to 'en' so isolated unit tests keep deterministic English labels;
// the application root wraps <App /> in <I18nProvider> which defaults to German ('de').
const I18nContext = createContext<I18nContextValue>({
  lang: 'en',
  setLang: () => {},
  toggleLang: () => {},
  t: translations.en,
});

export function I18nProvider({ children, initialLang }: { children: ReactNode; initialLang?: Language }) {
  const [lang, setLangState] = useState<Language>(() => {
    if (initialLang) return initialLang;
    try {
      const saved = window.localStorage.getItem(LANG_STORAGE_KEY);
      if (saved === 'de' || saved === 'en') return saved;
    } catch {
      // Ignore storage errors
    }
    return 'de';
  });

  useEffect(() => {
    document.documentElement.lang = lang;
    try {
      window.localStorage.setItem(LANG_STORAGE_KEY, lang);
    } catch {
      // Ignore storage errors
    }
  }, [lang]);

  const setLang = (next: Language) => setLangState(next);
  const toggleLang = () => setLangState((cur) => (cur === 'de' ? 'en' : 'de'));

  return (
    <I18nContext.Provider value={{ lang, setLang, toggleLang, t: translations[lang] }}>
      {children}
    </I18nContext.Provider>
  );
}

export function useI18n(): I18nContextValue {
  return useContext(I18nContext);
}
