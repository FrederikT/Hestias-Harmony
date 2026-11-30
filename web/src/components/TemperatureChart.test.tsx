import { render, screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { TemperatureChart } from './TemperatureChart';
import type { HistoryResponse } from '../types/climate';

describe('TemperatureChart', () => {
  it('renders a circle marker for single-point series and marks incomplete stats', () => {
    const history: HistoryResponse = {
      metric: 'temperature',
      fromUtc: '2026-11-30T00:00:00Z',
      toUtc: '2026-11-30T12:00:00Z',
      series: [
        {
          spaceId: 'sp-1',
          spaceName: 'Study',
          zoneType: 'indoor',
          unit: '°C',
          points: [
            {
              observedAtUtc: '2026-11-30T06:00:00Z',
              value: 21.5,
              rawValue: 21.5,
              qualityStatus: 'ok',
            },
          ],
          stats: {
            min: 21.5,
            max: 21.5,
            timeWeightedAvg: 21.5,
            sampleCount: 1,
            dataIncomplete: true,
          },
        },
      ],
    };

    const { container } = render(<TemperatureChart history={history} loading={false} />);
    expect(container.querySelector('circle')).not.toBeNull();
    expect(screen.getByText('Incomplete')).toBeInTheDocument();
    expect(screen.getByText('21.5 °C')).toBeInTheDocument();
  });

  it('shows empty state when all readings are out_of_range', () => {
    const history: HistoryResponse = {
      metric: 'temperature',
      fromUtc: '2026-11-30T00:00:00Z',
      toUtc: '2026-11-30T12:00:00Z',
      series: [
        {
          spaceId: 'sp-1',
          spaceName: 'Study',
          zoneType: 'indoor',
          unit: '°C',
          points: [
            {
              observedAtUtc: '2026-11-30T06:00:00Z',
              value: 140.0,
              rawValue: 140.0,
              qualityStatus: 'out_of_range',
            },
          ],
          stats: { sampleCount: 0, dataIncomplete: true },
        },
      ],
    };

    render(<TemperatureChart history={history} loading={false} />);
    expect(screen.getByText(/No valid observations recorded/i)).toBeInTheDocument();
  });
});
