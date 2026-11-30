import { fireEvent, render, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { SpaceCard } from './SpaceCard';
import type { SpaceOverview } from '../types/climate';

describe('SpaceCard (UC-01 Temperature-Only Capability Awareness)', () => {
  it('renders temperature and derived advisory without empty CO2 or humidity fields', () => {
    const tempOnlySpace: SpaceOverview = {
      id: 'space-1',
      name: 'Study',
      zoneType: 'indoor',
      capabilities: ['temperature'],
      status: 'online',
      latestReadings: [
        {
          metricType: 'temperature',
          value: 23.4,
          rawValue: 23.4,
          unit: '°C',
          observedAtUtc: '2026-11-30T12:00:00Z',
          evidenceType: 'measured',
          qualityStatus: 'ok',
        },
      ],
      temperatureDeltaVsOutdoorC: 5.2,
      advisorySummary: 'Cooling potential: outdoor air is 5.2 °C cooler than indoors.',
      advisoryEvidenceType: 'derived',
    };

    render(
      <SpaceCard
        space={tempOnlySpace}
        selectedForChart={true}
        onToggleChart={vi.fn()}
      />
    );

    expect(screen.getByText('Study')).toBeInTheDocument();
    expect(screen.getByText('23.4 °C')).toBeInTheDocument();
    expect(screen.getByText('measured')).toBeInTheDocument();
    expect(screen.getByText('derived')).toBeInTheDocument();
    expect(screen.queryByText(/CO₂/i)).not.toBeInTheDocument();
    expect(screen.queryByText(/Relative Humidity/i)).not.toBeInTheDocument();
  });

  it('renders additional metrics dynamically when sensor capabilities include them', () => {
    const multiMetricSpace: SpaceOverview = {
      id: 'space-2',
      name: 'Living Area',
      zoneType: 'indoor',
      capabilities: ['temperature', 'relative_humidity'],
      status: 'online',
      latestReadings: [
        {
          metricType: 'temperature',
          value: 21.0,
          rawValue: 21.0,
          unit: '°C',
          observedAtUtc: '2026-11-30T12:00:00Z',
          evidenceType: 'measured',
          qualityStatus: 'ok',
        },
        {
          metricType: 'relative_humidity',
          value: 48.5,
          rawValue: 48.5,
          unit: '%',
          observedAtUtc: '2026-11-30T12:00:00Z',
          evidenceType: 'measured',
          qualityStatus: 'ok',
        },
      ],
    };

    render(
      <SpaceCard
        space={multiMetricSpace}
        selectedForChart={false}
        onToggleChart={vi.fn()}
      />
    );

    expect(screen.getByText(/Relative Humidity: 48.5 %/)).toBeInTheDocument();
  });

  it('requires two-step confirmation before deleting and surfaces non-ok quality status', () => {
    const onDelete = vi.fn();
    const suspectSpace: SpaceOverview = {
      id: 'space-3',
      name: 'Garden North',
      zoneType: 'outdoor',
      capabilities: ['temperature'],
      status: 'stale',
      latestReadings: [
        {
          metricType: 'temperature',
          value: 14.0,
          rawValue: 14.0,
          unit: '°C',
          observedAtUtc: '2026-11-30T08:00:00Z',
          evidenceType: 'measured',
          qualityStatus: 'stale',
        },
      ],
    };

    render(
      <SpaceCard
        space={suspectSpace}
        selectedForChart={false}
        onToggleChart={vi.fn()}
        canDelete={true}
        onDelete={onDelete}
      />
    );

    expect(screen.getByText(/Quality: stale/i)).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'Remove Garden North' }));
    expect(onDelete).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole('button', { name: 'Confirm remove' }));
    expect(onDelete).toHaveBeenCalledWith('space-3');
  });
});
