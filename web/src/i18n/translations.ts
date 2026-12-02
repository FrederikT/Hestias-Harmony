export type Language = 'de' | 'en';

export interface Translations {
  langCode: string;
  locale: string;
  switchToLight: string;
  switchToDark: string;
  switchLanguageLabel: string;
  brandSubtitle: string;
  tagline: string;
  navOverview: string;
  navHistory: string;
  navForecast: string;
  navSensors: string;
  navReports: string;

  // Login
  householdAccount: string;
  readOnlyWallDisplay: string;
  username: string;
  password: string;
  signIn: string;
  signingIn: string;
  kioskDisplayToken: string;
  connectDisplay: string;
  connecting: string;
  signInFailed: string;
  invalidKioskToken: string;

  // Topbar & general
  demoBadge: string;
  liveSse: string;
  polling: string;
  customizeWidgets: string;
  doneEditing: string;
  kioskView: string;
  exitKiosk: string;
  signOut: string;
  dismiss: string;
  loadingSpaces: string;
  checkingSession: string;
  cancel: string;
  delete: string;
  remove: string;
  confirmRemove: string;
  removing: string;
  saving: string;
  refresh: string;

  // Widget editor
  configureWidgetsTitle: string;
  widgetIndoorSummary: string;
  widgetSpacesGrid: string;
  widgetHistoryComparison: string;
  widgetSensorHealth: string;
  deviceDefaultView: string;
  defaultAllWidgets: string;
  dashboardNamePlaceholder: string;
  saveDashboard: string;

  // Indoor summary
  indoorAverage: string;
  indoorRange: string;
  indoorSummaryDerived: (count: number) => string;
  outdoorExcluded: string;
  noIndoorData: string;
  incomplete: string;

  // Zones, status, evidence, comfort, ventilation
  zone: Record<'indoor' | 'sheltered_outdoor' | 'outdoor', string>;
  status: Record<'online' | 'stale' | 'offline' | 'no_data', string>;
  evidence: Record<'measured' | 'derived' | 'estimated' | 'forecast', string>;
  metric: Record<string, string>;
  comfortState: Record<string, string>;
  ventAction: Record<string, string>;

  // SpaceCard
  inChart: string;
  compare: string;
  noTempYet: string;
  qualityLabel: string;
  deltaOutdoor: string;
  advisory: string;
  ventilating: string;
  noActiveSession: string;
  updating: string;
  stopSession: string;
  startVentilation: string;
  updatedAt: (time: string) => string;
  awaitingSensorData: string;

  // History & chart
  historyTitle: string;
  historySubtitle: string;
  exportCsv: string;
  exporting: string;
  loadingHistory: string;
  selectSpaceForChart: string;
  noValidObservations: string;
  updatingChart: string;
  timeWeightedAvg: string;
  minMax: string;
  samples: string;

  // Forecast & weather
  forecastTitle: string;
  forecastSubtitle: string;
  weatherLabel: string;
  trendLabel: string;
  upcomingCoolingWindows: string;
  outdoorForecastCooler: (delta: string) => string;
  outdoorForecastTemp: (temp: string) => string;
  estimatedVentPhases: string;
  estimatedNotVerified: string;
  confidence: (pct: number) => string;
  detectedAnomalies: (count: number) => string;

  // Sensors & Sentinel
  sensorsTitle: string;
  sensorsSubtitle: string;
  sentinelOptional: string;
  sentinelEnabled: (src: string) => string;
  sentinelDisabled: string;
  noSensorsYet: string;
  sourceLabel: string;
  batteryLabel: string;
  lastContact: string;
  never: string;
  assignedSpace: string;
  unassigned: string;
  forwardToSentinel: string;
  hideCalibration: string;
  calibrationHistory: string;
  calibrationOffsetHistory: string;
  tempOffsetLabel: string;
  reasonReferenceLabel: string;
  reasonPlaceholder: string;
  saveOffset: string;
  noCalibrationOffsets: string;

  // Notifications
  notificationsTitle: string;
  unreadCount: (n: number) => string;
  noAlertsYet: string;
  markRead: string;
  actionLabel: string;

  // Monthly reports
  monthlyReportsTitle: string;
  monthlyReportsSubtitle: string;
  generatePrevMonth: string;
  generating: string;
  noMonthlyReportsYet: string;
  indoorAvgLabel: string;
  unavailable: string;
  vsPrevMonth: string;
  sessionsLabel: string;
  noData: string;

  // Comfort profiles
  comfortProfilesTitle: string;
  comfortProfilesSubtitle: string;
  indoorSpaceLabel: string;
  profileNameLabel: string;
  profileNamePlaceholder: string;
  seasonLabel: string;
  seasonAll: string;
  seasonSummer: string;
  seasonWinter: string;
  seasonTransition: string;
  minTempLabel: string;
  maxTempLabel: string;
  fromLabel: string;
  toLabel: string;
  quietFromLabel: string;
  quietToLabel: string;
  saveProfile: string;
  noCustomProfiles: string;
  targetLabel: string;

  // Add space
  addSpaceTitle: string;
  spaceNameLabel: string;
  spaceNamePlaceholder: string;
  zoneTypeLabel: string;
  addSpaceBtn: string;
  adding: string;
}

export const translations: Record<Language, Translations> = {
  de: {
    langCode: 'DE',
    locale: 'de-DE',
    switchToLight: 'Zum hellen Design wechseln',
    switchToDark: 'Zum dunklen Design wechseln',
    switchLanguageLabel: 'Sprache wechseln (DE / EN)',
    brandSubtitle: 'Raumklima & Lüftungsberater',
    tagline: 'Selbstgehostete Raumklimaanalyse & nachvollziehbarer Lüftungsberater.',
    navOverview: 'Übersicht',
    navHistory: 'Verlauf',
    navForecast: 'Prognose',
    navSensors: 'Sensoren',
    navReports: 'Berichte',

    householdAccount: 'Haushaltskonto',
    readOnlyWallDisplay: 'Nur-Lese-Wanddisplay',
    username: 'Benutzername',
    password: 'Passwort',
    signIn: 'Anmelden',
    signingIn: 'Anmeldung…',
    kioskDisplayToken: 'Kiosk-Display-Token',
    connectDisplay: 'Display verbinden',
    connecting: 'Verbinde…',
    signInFailed: 'Anmeldung fehlgeschlagen',
    invalidKioskToken: 'Ungültiger Kiosk-Token',

    demoBadge: 'Synthetische Temp-Only-Demo',
    liveSse: 'Live-SSE',
    polling: 'Abruf',
    customizeWidgets: 'Widgets anpassen',
    doneEditing: 'Bearbeitung beenden',
    kioskView: 'Kiosk-Ansicht',
    exitKiosk: 'Kiosk beenden',
    signOut: 'Abmelden',
    dismiss: 'Schließen',
    loadingSpaces: 'Lade Klimabereiche…',
    checkingSession: 'Prüfe Sitzung…',
    cancel: 'Abbrechen',
    delete: 'Löschen',
    remove: 'Entfernen',
    confirmRemove: 'Entfernen bestätigen',
    removing: 'Entferne…',
    saving: 'Speichere…',
    refresh: 'Aktualisieren',

    configureWidgetsTitle: 'Dashboard-Widgets konfigurieren',
    widgetIndoorSummary: 'Innenraum-Übersicht',
    widgetSpacesGrid: 'Messbereiche',
    widgetHistoryComparison: 'Verlauf & Vergleich',
    widgetSensorHealth: 'Sensoren & Kalibrierung',
    deviceDefaultView: 'Standardansicht dieses Geräts',
    defaultAllWidgets: 'Standard (alle Widgets)',
    dashboardNamePlaceholder: 'z. B. Wohnzimmer-Tablet',
    saveDashboard: 'Dashboard speichern',

    indoorAverage: 'Innenraum-Durchschnitt',
    indoorRange: 'Innenraum-Spanne',
    indoorSummaryDerived: (count) => `abgeleitet · ${count} Innenräume`,
    outdoorExcluded: 'Außen- & Terrassenwerte ausgeschlossen',
    noIndoorData: 'Keine Innenraumdaten',
    incomplete: 'Unvollständig',

    zone: {
      indoor: 'Innenraum',
      sheltered_outdoor: 'Geschützter Außenbereich',
      outdoor: 'Außenbereich',
    },
    status: {
      online: 'Live',
      stale: 'Veraltet',
      offline: 'Offline',
      no_data: 'Keine Daten',
    },
    evidence: {
      measured: 'gemessen',
      derived: 'abgeleitet',
      estimated: 'geschätzt',
      forecast: 'Prognose',
    },
    metric: {
      temperature: 'Temperatur',
      relative_humidity: 'Relative Luftfeuchte',
      co2: 'CO₂',
      air_quality: 'Luftqualität',
      voc: 'VOC',
    },
    comfortState: {
      optimal: 'optimal',
      too_warm: 'zu warm',
      too_cool: 'zu kühl',
      too_cold: 'zu kalt',
      too_humid: 'zu feucht',
      too_dry: 'zu trocken',
    },
    ventAction: {
      ventilate_now: 'Jetzt lüften',
      stop_ventilation: 'Lüften beenden',
      avoid_ventilation: 'Lüften vermeiden',
      no_action: 'Klimastatus',
    },

    inChart: 'Im Verlauf',
    compare: '+ Vergleichen',
    noTempYet: 'Noch kein Temperaturmesswert vorhanden',
    qualityLabel: 'Qualität',
    deltaOutdoor: 'Δ Außen',
    advisory: 'Hinweis',
    ventilating: 'Lüftet',
    noActiveSession: 'Keine aktive Lüftungssitzung',
    updating: 'Aktualisiere…',
    stopSession: 'Sitzung beenden',
    startVentilation: 'Lüften starten',
    updatedAt: (time) => `Aktualisiert ${time}`,
    awaitingSensorData: 'Warte auf Sensordaten',

    historyTitle: 'Temperaturverlauf & Vergleich',
    historySubtitle: 'Zeitgewichteter Mittelwert mit Lücken-Kennzeichnung (FR-014, FR-033).',
    exportCsv: 'CSV exportieren',
    exporting: 'Exportiere…',
    loadingHistory: 'Lade Temperaturverlauf…',
    selectSpaceForChart: 'Mindestens einen Bereich auswählen, um den Verlauf anzuzeigen.',
    noValidObservations: 'Keine gültigen Messwerte im gewählten Zeitraum vorhanden.',
    updatingChart: 'Aktualisiere Diagramm…',
    timeWeightedAvg: 'Zeitgew. Ø',
    minMax: 'Min / Max',
    samples: 'Messpunkte',

    forecastTitle: 'Kurzzeit-Prognose & Muster',
    forecastSubtitle: 'Klassisches deterministisches Trend- & Tagesgangmodell (ohne generative KI). Unsicherheit wird explizit ausgewiesen.',
    weatherLabel: 'Wetter',
    trendLabel: 'Trend',
    upcomingCoolingWindows: 'Kommende optimale Abkühlfenster',
    outdoorForecastCooler: (delta) => `Außenprognose bis zu ${delta} °C kühler`,
    outdoorForecastTemp: (temp) => `Außenprognose: ${temp} °C`,
    estimatedVentPhases: 'Geschätzte Lüftungsphasen',
    estimatedNotVerified: 'geschätzt (nicht sensorgeprüft)',
    confidence: (pct) => `${pct} % Konfidenz`,
    detectedAnomalies: (count) => `Erkannte Anomalien (${count})`,

    sensorsTitle: 'Sensoren & Kalibrierungs-Herkunft',
    sensorsSubtitle: 'Offsets gelten für eingehende Messwerte; unveränderte Rohwerte bleiben dauerhaft erhalten (FR-008, FR-009).',
    sentinelOptional: "Persephone's Sentinel (Optional)",
    sentinelEnabled: (src) => `Aktiv (${src})`,
    sentinelDisabled: 'Deaktiviert (Standard)',
    noSensorsYet: 'Noch keine Sensoren erkannt.',
    sourceLabel: 'Quelle',
    batteryLabel: 'Batterie',
    lastContact: 'Letzter Kontakt',
    never: 'Nie',
    assignedSpace: 'Zugeordneter Bereich',
    unassigned: 'Nicht zugeordnet',
    forwardToSentinel: "An Persephone's Sentinel weiterleiten (Opt-in)",
    hideCalibration: 'Kalibrierung ausblenden',
    calibrationHistory: 'Kalibrierungsverlauf',
    calibrationOffsetHistory: 'Verlauf der Kalibrierungs-Offsets',
    tempOffsetLabel: 'Temp.-Offset (°C)',
    reasonReferenceLabel: 'Begründung / Referenz',
    reasonPlaceholder: 'z. B. Mit Referenzthermometer abgeglichen',
    saveOffset: 'Offset speichern',
    noCalibrationOffsets: 'Keine Kalibrierungs-Offsets für diesen Sensor gespeichert (Rohwert = korrigierter Wert).',

    notificationsTitle: 'Benachrichtigungen & Hinweise',
    unreadCount: (n) => `${n} ungelesen`,
    noAlertsYet: 'Noch keine Hinweise aufgezeichnet. Verworfene Push-Hinweise bleiben hier archiviert.',
    markRead: 'Als gelesen markieren',
    actionLabel: 'Aktion',

    monthlyReportsTitle: 'Monatliche Klimaberichte',
    monthlyReportsSubtitle: 'Werden nach jedem abgeschlossenen Kalendermonat automatisch erzeugt; fehlende Sensoren werden explizit ausgewiesen (FR-046, FR-047).',
    generatePrevMonth: 'Vormonat erzeugen',
    generating: 'Erzeuge…',
    noMonthlyReportsYet: 'Noch keine abgeschlossenen Monatsberichte vorhanden.',
    indoorAvgLabel: 'Innenraum-Ø',
    unavailable: 'nicht verfügbar',
    vsPrevMonth: 'ggü. Vormonat',
    sessionsLabel: 'Sitzungen',
    noData: 'keine Daten',

    comfortProfilesTitle: 'Komfortprofile (Zeit & Saison)',
    comfortProfilesSubtitle: 'Raumspezifische Temperaturziele, Zeitpläne und Ruhezeiten für Benachrichtigungen konfigurieren (FR-016, FR-017).',
    indoorSpaceLabel: 'Innenraum',
    profileNameLabel: 'Profilname',
    profileNamePlaceholder: 'z. B. Nachtabsenkung',
    seasonLabel: 'Saison',
    seasonAll: 'Ganzjährig',
    seasonSummer: 'Sommer',
    seasonWinter: 'Winter',
    seasonTransition: 'Übergang',
    minTempLabel: 'Min °C',
    maxTempLabel: 'Max °C',
    fromLabel: 'Von',
    toLabel: 'Bis',
    quietFromLabel: 'Ruhe von',
    quietToLabel: 'Ruhe bis',
    saveProfile: 'Profil speichern',
    noCustomProfiles: 'Noch keine eigenen Profile vorhanden; Räume nutzen den Standardbereich 19,0–23,0 °C.',
    targetLabel: 'Ziel',

    addSpaceTitle: 'Messbereich hinzufügen',
    spaceNameLabel: 'Name',
    spaceNamePlaceholder: 'z. B. Schlafzimmer',
    zoneTypeLabel: 'Zonentyp',
    addSpaceBtn: 'Bereich anlegen',
    adding: 'Lege an…',
  },

  en: {
    langCode: 'EN',
    locale: 'en-US',
    switchToLight: 'Switch to Light Mode',
    switchToDark: 'Switch to Dark Mode',
    switchLanguageLabel: 'Switch language (DE / EN)',
    brandSubtitle: 'Indoor Climate & Ventilation',
    tagline: 'Self-hosted indoor climate analytics & explainable ventilation advisor.',
    navOverview: 'Overview',
    navHistory: 'History',
    navForecast: 'Forecast',
    navSensors: 'Sensors',
    navReports: 'Reports',

    householdAccount: 'Household Account',
    readOnlyWallDisplay: 'Read-Only Wall Display',
    username: 'Username',
    password: 'Password',
    signIn: 'Sign in',
    signingIn: 'Signing in…',
    kioskDisplayToken: 'Kiosk Display Token',
    connectDisplay: 'Connect Display',
    connecting: 'Connecting…',
    signInFailed: 'Sign-in failed',
    invalidKioskToken: 'Invalid kiosk token',

    demoBadge: 'Synthetic Temp-Only Demo',
    liveSse: 'Live SSE',
    polling: 'Polling',
    customizeWidgets: 'Customize Widgets',
    doneEditing: 'Done Editing',
    kioskView: 'Kiosk View',
    exitKiosk: 'Exit Kiosk',
    signOut: 'Sign out',
    dismiss: 'Dismiss',
    loadingSpaces: 'Loading climate spaces…',
    checkingSession: 'Checking session…',
    cancel: 'Cancel',
    delete: 'Delete',
    remove: 'Remove',
    confirmRemove: 'Confirm remove',
    removing: 'Removing…',
    saving: 'Saving…',
    refresh: 'Refresh',

    configureWidgetsTitle: 'Configure Dashboard Widgets',
    widgetIndoorSummary: 'Indoor Summary',
    widgetSpacesGrid: 'Measurement Spaces',
    widgetHistoryComparison: 'History & Comparison',
    widgetSensorHealth: 'Sensors & Calibration',
    deviceDefaultView: 'Device Default View',
    defaultAllWidgets: 'Default All Widgets',
    dashboardNamePlaceholder: 'e.g. Living Wall Tablet',
    saveDashboard: 'Save Dashboard',

    indoorAverage: 'Indoor Average',
    indoorRange: 'Indoor Range',
    indoorSummaryDerived: (count) => `derived · ${count} indoor spaces`,
    outdoorExcluded: 'Outdoor & patio excluded',
    noIndoorData: 'No indoor data',
    incomplete: 'Incomplete',

    zone: {
      indoor: 'Indoor',
      sheltered_outdoor: 'Sheltered Outdoor',
      outdoor: 'Outdoor',
    },
    status: {
      online: 'Live',
      stale: 'stale',
      offline: 'offline',
      no_data: 'no data',
    },
    evidence: {
      measured: 'measured',
      derived: 'derived',
      estimated: 'estimated',
      forecast: 'forecast',
    },
    metric: {
      temperature: 'Temperature',
      relative_humidity: 'Relative Humidity',
      co2: 'CO₂',
      air_quality: 'Air Quality',
      voc: 'VOC',
    },
    comfortState: {
      optimal: 'optimal',
      too_warm: 'too warm',
      too_cool: 'too cool',
      too_cold: 'too cold',
      too_humid: 'too humid',
      too_dry: 'too dry',
    },
    ventAction: {
      ventilate_now: 'Ventilate Now',
      stop_ventilation: 'Stop Ventilation',
      avoid_ventilation: 'Avoid Ventilation',
      no_action: 'Climate Status',
    },

    inChart: 'In chart',
    compare: '+ Compare',
    noTempYet: 'No temperature reading available yet',
    qualityLabel: 'Quality',
    deltaOutdoor: 'Δ Outdoor',
    advisory: 'Advisory',
    ventilating: 'Ventilating',
    noActiveSession: 'No active ventilation session',
    updating: 'Updating…',
    stopSession: 'Stop Session',
    startVentilation: 'Start Ventilation',
    updatedAt: (time) => `Updated ${time}`,
    awaitingSensorData: 'Awaiting sensor data',

    historyTitle: 'Temperature History & Comparison',
    historySubtitle: 'Time-weighted average with gap awareness (FR-014, FR-033).',
    exportCsv: 'Export CSV',
    exporting: 'Exporting…',
    loadingHistory: 'Loading temperature history…',
    selectSpaceForChart: 'Select at least one space to display temperature history.',
    noValidObservations: 'No valid observations recorded in the selected time range.',
    updatingChart: 'Updating chart…',
    timeWeightedAvg: 'Time-weighted avg',
    minMax: 'Min / Max',
    samples: 'Samples',

    forecastTitle: 'Short-Term Forecast & Patterns',
    forecastSubtitle: 'Classical deterministic trend + diurnal model (zero generative AI). Uncertainty is explicitly labeled.',
    weatherLabel: 'Weather',
    trendLabel: 'Trend',
    upcomingCoolingWindows: 'Upcoming Optimal Cooling Windows',
    outdoorForecastCooler: (delta) => `outdoor forecast up to ${delta} °C cooler`,
    outdoorForecastTemp: (temp) => `Outdoor forecast: ${temp} °C`,
    estimatedVentPhases: 'Estimated Ventilation Phases',
    estimatedNotVerified: 'estimated (not sensor-verified)',
    confidence: (pct) => `${pct}% confidence`,
    detectedAnomalies: (count) => `Detected Anomalies (${count})`,

    sensorsTitle: 'Sensors & Calibration Provenance',
    sensorsSubtitle: 'Offsets apply to incoming readings while preserving immutable raw values (FR-008, FR-009).',
    sentinelOptional: "Persephone's Sentinel (Optional)",
    sentinelEnabled: (src) => `Enabled (${src})`,
    sentinelDisabled: 'Disabled (default)',
    noSensorsYet: 'No sensors discovered yet.',
    sourceLabel: 'Source',
    batteryLabel: 'Battery',
    lastContact: 'Last contact',
    never: 'Never',
    assignedSpace: 'Assigned Space',
    unassigned: 'Unassigned',
    forwardToSentinel: "Forward to Persephone's Sentinel (opt-in)",
    hideCalibration: 'Hide Calibration',
    calibrationHistory: 'Calibration History',
    calibrationOffsetHistory: 'Calibration Offset History',
    tempOffsetLabel: 'Temp Offset (°C)',
    reasonReferenceLabel: 'Reason / Reference',
    reasonPlaceholder: 'e.g. Verified against reference thermometer',
    saveOffset: 'Save Offset',
    noCalibrationOffsets: 'No calibration offsets recorded for this sensor (raw = corrected).',

    notificationsTitle: 'Notifications & Alerts',
    unreadCount: (n) => `${n} unread`,
    noAlertsYet: 'No alerts recorded yet. Dismissed push alerts remain archived here.',
    markRead: 'Mark read',
    actionLabel: 'Action',

    monthlyReportsTitle: 'Monthly Climate Reports',
    monthlyReportsSubtitle: 'Automatically generated after each completed calendar month; missing sensors are explicitly noted (FR-046, FR-047).',
    generatePrevMonth: 'Generate Previous Month',
    generating: 'Generating…',
    noMonthlyReportsYet: 'No completed monthly reports generated yet.',
    indoorAvgLabel: 'Indoor avg',
    unavailable: 'unavailable',
    vsPrevMonth: 'vs prev month',
    sessionsLabel: 'Sessions',
    noData: 'no data',

    comfortProfilesTitle: 'Comfort Profiles (Time & Season)',
    comfortProfilesSubtitle: 'Configure room-specific temperature targets, schedules, and notification quiet hours (FR-016, FR-017).',
    indoorSpaceLabel: 'Indoor Space',
    profileNameLabel: 'Profile Name',
    profileNamePlaceholder: 'e.g. Night Cool',
    seasonLabel: 'Season',
    seasonAll: 'All Year',
    seasonSummer: 'Summer',
    seasonWinter: 'Winter',
    seasonTransition: 'Transition',
    minTempLabel: 'Min °C',
    maxTempLabel: 'Max °C',
    fromLabel: 'From',
    toLabel: 'To',
    quietFromLabel: 'Quiet From',
    quietToLabel: 'Quiet To',
    saveProfile: 'Save Profile',
    noCustomProfiles: 'No custom profiles yet; spaces use the 19.0–23.0 °C default baseline.',
    targetLabel: 'Target',

    addSpaceTitle: 'Add Measurement Space',
    spaceNameLabel: 'Name',
    spaceNamePlaceholder: 'e.g. Bedroom',
    zoneTypeLabel: 'Zone Type',
    addSpaceBtn: 'Add Space',
    adding: 'Adding…',
  },
};
