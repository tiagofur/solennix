import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen } from '@tests/customRender';
import { AdminActivationPanel } from './AdminActivationPanel';
import { analyticsService, type ActivationReport } from '@/services/analyticsService';

vi.mock('@/services/analyticsService', () => ({
  analyticsService: { getActivationReport: vi.fn(), track: vi.fn() },
}));

const report: ActivationReport = {
  funnel: {
    window_days: 30,
    registered: 8,
    catalog_ready: 6,
    first_quote: 4,
    quote_shared: 2,
    client_viewed: 1,
    event_confirmed: 1,
    payment_logged: 0,
    shared_within_7d: 2,
  },
  by_vertical: [
    { vertical: 'catering', registered: 4, shared_within_7d: 1, event_confirmed: 1 },
    { vertical: 'none', registered: 4, shared_within_7d: 1, event_confirmed: 0 },
  ],
  cohorts: [
    { week_start: '2026-11-30', size: 4, active: [2, null] },
    { week_start: '2026-12-07', size: 0, active: [null] },
    { week_start: '2026-12-14', size: 3, active: [] },
  ],
};

describe('AdminActivationPanel', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('renders the funnel, the vertical split and the cohort table', async () => {
    vi.mocked(analyticsService.getActivationReport).mockResolvedValue(report);
    render(<AdminActivationPanel />);

    expect(await screen.findByText('Activación y retención')).toBeInTheDocument();
    expect(analyticsService.getActivationReport).toHaveBeenCalledWith(8);
    // Target KPI: 2 of 8 shared within 7 days.
    expect(screen.getByText('Compartieron en 7 días').nextSibling).toHaveTextContent('25%');
    expect(screen.getByText('4 · 50%')).toBeInTheDocument();
    expect(screen.getByText('Banquetes y catering')).toBeInTheDocument();
    expect(screen.getByText('Sin catálogo de ejemplo')).toBeInTheDocument();
    // Cohort 2026-11-30: 2 of 4 came back in week 1; week 2 still in progress.
    expect(screen.getByText('2026-11-30')).toBeInTheDocument();
    expect(screen.getAllByText('S1')).toHaveLength(1);
    expect(screen.getAllByText('S2')).toHaveLength(1);
    // Empty cohort never divides by zero.
    expect(screen.queryByText('NaN%')).not.toBeInTheDocument();
  });

  it('shows an error when the report fails', async () => {
    vi.mocked(analyticsService.getActivationReport).mockRejectedValue(new Error('boom'));
    render(<AdminActivationPanel />);
    expect(await screen.findByText('No se pudo cargar el reporte de activación')).toBeInTheDocument();
  });
});
