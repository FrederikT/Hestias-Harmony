import type { Language } from './translations';

const DEMO_SPACE_NAMES_DE: Record<string, string> = {
  'Living Area': 'Wohnbereich',
  Study: 'Arbeitszimmer',
  'Covered Patio': 'Überdachte Terrasse',
  'Garden North': 'Garten Nord',
};

const PROFILE_NAMES_DE: Record<string, string> = {
  'Default Baseline': 'Standardprofil',
  Default: 'Standard',
};

const TREND_DE: Record<string, string> = {
  stable: 'stabil',
  rising: 'steigend',
  falling: 'fallend',
  insufficient_data: 'unzureichende Daten',
};

const WEATHER_STATUS_DE: Record<string, string> = {
  ok: 'OK',
  unconfigured: 'nicht konfiguriert',
  unavailable: 'nicht verfügbar',
  stale: 'veraltet',
};

const WEATHER_PROVIDER_DE: Record<string, string> = {
  none: 'kein Provider',
};

const SEASON_DE: Record<string, string> = {
  all: 'Ganzjährig',
  summer: 'Sommer',
  winter: 'Winter',
  transition: 'Übergang',
};

const AVAILABILITY_DE: Record<string, string> = {
  online: 'Online',
  offline: 'Offline',
  unknown: 'Unbekannt',
};

const ACTION_DE: Record<string, string> = {
  'Start ventilation': 'Lüften starten',
  'Stop ventilation session': 'Lüftungssitzung beenden',
};

export function localizeSpaceName(name: string, lang: Language): string {
  if (lang !== 'de') return name;
  return DEMO_SPACE_NAMES_DE[name] ?? name;
}

export function localizeProfileName(name: string, lang: Language): string {
  if (lang !== 'de') return name;
  return PROFILE_NAMES_DE[name] ?? name;
}

export function localizeTrend(trend: string, lang: Language): string {
  if (lang !== 'de') return trend.replaceAll('_', ' ');
  return TREND_DE[trend] ?? trend.replaceAll('_', ' ');
}

export function localizeWeatherStatus(status: string, lang: Language): string {
  if (lang !== 'de') return status;
  return WEATHER_STATUS_DE[status] ?? status;
}

export function localizeWeatherProvider(provider: string, lang: Language): string {
  if (lang !== 'de') return provider;
  return WEATHER_PROVIDER_DE[provider] ?? provider;
}

export function localizeSeason(season: string, lang: Language): string {
  if (lang !== 'de') return season;
  return SEASON_DE[season] ?? season;
}

export function localizeAvailability(avail: string, lang: Language): string {
  if (lang !== 'de') return avail;
  return AVAILABILITY_DE[avail] ?? avail;
}

export function localizeRecommendedAction(action: string, lang: Language): string {
  if (lang !== 'de') return action;
  return ACTION_DE[action] ?? action;
}

/**
 * Translates deterministic English backend advisory, notification, weather, and analytics
 * strings into natural German when lang === 'de', while preserving unknown custom text.
 */
export function localizeBackendText(text: string, lang: Language): string {
  if (lang !== 'de' || !text) return text;

  let out = text;

  // Replace known demo space names at the beginning of notification titles (e.g. "Study: Favorable ventilation window")
  for (const [enName, deName] of Object.entries(DEMO_SPACE_NAMES_DE)) {
    if (out.startsWith(`${enName}: `)) {
      out = `${deName}: ${out.slice(enName.length + 2)}`;
    }
  }

  // Notification titles
  out = out.replace(/: Favorable ventilation window$/, ': Günstiges Lüftungsfenster');
  out = out.replace(/: Consider ending ventilation$/, ': Lüften ggf. beenden');

  // Ventilation & comfort reasons
  const patterns: [RegExp, (...args: string[]) => string][] = [
    [
      /^Indoor ([\d.-]+) °C exceeds (.+?) target max ([\d.-]+) °C and outdoor air is ([\d.-]+) °C cooler \(([\d.-]+) °C\)\.$/,
      (_m, inT, prof, maxT, delta, outT) =>
        `Innen ${inT} °C überschreitet das Zielmaximum (${localizeProfileName(prof, 'de')}: ${maxT} °C), und die Außenluft ist ${delta} °C kühler (${outT} °C).`,
    ],
    [
      /^Indoor ([\d.-]+) °C is within (.+?) target \(([\d.-]+)–([\d.-]+) °C\)\. No temperature-driven ventilation needed\.$/,
      (_m, inT, prof, minT, maxT) =>
        `Innen ${inT} °C liegt im Zielbereich (${localizeProfileName(prof, 'de')}: ${minT}–${maxT} °C). Temperaturbedingt kein Lüften erforderlich.`,
    ],
    [
      /^Indoor ([\d.-]+) °C is within target range \(([\d.-]+)–([\d.-]+) °C\)\.?$/,
      (_m, inT, minT, maxT) =>
        `Innen ${inT} °C liegt im Zielbereich (${minT}–${maxT} °C).`,
    ],
    [
      /^Temperature-only baseline: outdoor air \(([\d.-]+) °C\) is cooler than indoors \(([\d.-]+) °C\); air quality\/humidity not measured\.$/,
      (_m, outT, inT) =>
        `Nur-Temperatur-Modus: Außenluft (${outT} °C) ist kühler als innen (${inT} °C); Luftqualität und Luftfeuchte werden nicht gemessen.`,
    ],
    [
      /^No valid indoor temperature available; ventilation recommendation paused\.$/,
      () => 'Kein gültiger Innentemperaturwert verfügbar; Lüftungsempfehlung pausiert.',
    ],
    [
      /^Temperature-only mode: no humidity or CO₂ sensors attached\.$/,
      () => 'Nur-Temperatur-Modus: keine Luftfeuchte- oder CO₂-Sensoren verbunden.',
    ],
    [
      /^Cooling potential: outdoor air is ([\d.-]+) °C cooler than indoors\.$/,
      (_m, delta) => `Abkühlpotenzial: Außenluft ist ${delta} °C kühler als innen.`,
    ],
    [
      /^Outdoor air is warmer than indoors; keep windows closed to avoid heat gain\.$/,
      () => 'Außenluft ist wärmer als innen; Fenster geschlossen halten, um Aufheizung zu vermeiden.',
    ],
    [
      /^Derived from (\d+) hours \((\d+) valid observations\) using classical trend \+ diurnal profile\.$/,
      (_m, hrs, pts) =>
        `Abgeleitet aus ${hrs} Stunden (${pts} gültige Messwerte) mittels klassischem Trend- und Tagesgangmodell.`,
    ],
    [
      /^Limited data basis \(([\d.]+) hours, (\d+) points\); forecasts carry wider uncertainty\.$/,
      (_m, hrs, pts) =>
        `Begrenzte Datenbasis (${hrs} Stunden, ${pts} Messwerte); Prognosen haben erhöhte Unsicherheit.`,
    ],
    [
      /^Latest valid reading is ([\d.]+) hours old; forecasts carry elevated uncertainty\.$/,
      (_m, hrs) =>
        `Letzter gültiger Messwert ist ${hrs} Stunden alt; Prognosen haben erhöhte Unsicherheit.`,
    ],
    [
      /^Insufficient historical observations for trend or forecast estimation\.$/,
      () => 'Unzureichende historische Messwerte für Trend- oder Prognoseschätzung.',
    ],
    [
      /^External weather provider not configured \(set HESTIA_WEATHER_LAT and HESTIA_WEATHER_LON\)\.?$/,
      () => 'Externer Wetter-Provider nicht konfiguriert (optional über HESTIA_WEATHER_LAT und HESTIA_WEATHER_LON).',
    ],
    [
      /^External weather provider is not configured\.$/,
      () => 'Externer Wetter-Provider ist nicht konfiguriert.',
    ],
  ];

  for (const [regex, replacer] of patterns) {
    if (regex.test(out)) {
      return out.replace(regex, replacer);
    }
  }

  return out;
}
