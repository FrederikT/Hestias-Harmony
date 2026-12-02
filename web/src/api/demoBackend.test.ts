import { describe, expect, it } from 'vitest';
import { demoBackend } from './demoBackend';

describe('demoBackend', () => {
  it('enforces zone integrity by excluding outdoor and sheltered outdoor spaces from indoorSummary', async () => {
    const overview = await demoBackend.getOverview();
    expect(overview.syntheticDemoMode).toBe(true);
    expect(overview.spaces.length).toBeGreaterThanOrEqual(4);

    const indoorSpaces = overview.spaces.filter((s) => s.zoneType === 'indoor');
    expect(overview.indoorSummary.includedSpaceCount).toBe(indoorSpaces.length);

    const outdoorSpaces = overview.spaces.filter((s) => s.zoneType !== 'indoor');
    expect(outdoorSpaces.length).toBeGreaterThanOrEqual(2);
    for (const outdoor of outdoorSpaces) {
      expect(outdoor.ventilation).toBeUndefined();
      expect(outdoor.comfort).toBeUndefined();
    }
  });

  it('produces an explainable cooling recommendation and optimal state matching the domain contract', async () => {
    const overview = await demoBackend.getOverview();
    const living = overview.spaces.find((s) => s.id === 'space-living');
    expect(living).toBeDefined();
    expect(living?.ventilation?.action).toBe('ventilate_now');
    expect(living?.ventilation?.evidenceType).toBe('derived');

    const study = overview.spaces.find((s) => s.id === 'space-study');
    expect(study?.comfort?.subStates[0]?.state).toBe('optimal');

    const analytics = await demoBackend.getSpaceAnalytics('space-living');
    expect(analytics.optimalWindows.length).toBeGreaterThan(0);
    expect(analytics.optimalWindows[0].expectedDeltaC).toBeGreaterThan(0);
  });

  it('generates deterministic history series and supports manual ventilation sessions', async () => {
    const history = await demoBackend.getHistory(['space-living', 'space-garden'], '24h');
    expect(history.series).toHaveLength(2);
    expect(history.series[0].points.length).toBeGreaterThan(20);

    const started = await demoBackend.startSession('space-living', 'cooling');
    expect(started.endedAtUtc).toBeNull();

    const stopped = await demoBackend.stopSession(started.id);
    expect(stopped.endedAtUtc).not.toBeNull();
    expect(stopped.goalAchieved).toBe(true);
  });
});
