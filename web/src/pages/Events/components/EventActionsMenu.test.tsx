import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, fireEvent, waitFor } from '@testing-library/react';
import { EventActionsMenu } from './EventActionsMenu';
import { analyticsService } from '../../../services/analyticsService';
import { downloadEventPDF } from '../../../services/pdfService';

vi.mock('../../../services/pdfService', () => ({
  downloadEventPDF: vi.fn(),
}));

vi.mock('../../../services/analyticsService', () => ({
  analyticsService: { track: vi.fn() },
}));

vi.mock('../../../hooks/useToast', () => ({
  useToast: () => ({ addToast: vi.fn() }),
}));

vi.mock('../../../lib/errorHandler', () => ({
  logError: vi.fn(),
}));

vi.mock('react-i18next', () => ({
  useTranslation: () => ({ t: (key: string) => key }),
}));

const renderMenu = () =>
  render(
    <EventActionsMenu eventId="event-1" isDownpaymentMet viewMode="summary" paymentsCount={0} />,
  );

describe('EventActionsMenu', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('records quote_shared after the budget PDF downloads', async () => {
    vi.mocked(downloadEventPDF).mockResolvedValue(undefined);
    renderMenu();

    fireEvent.click(screen.getByRole('button', { name: 'common:actions.more' }));
    fireEvent.click(screen.getByRole('menuitem', { name: 'events:summary.actions.budget' }));

    await waitFor(() => expect(analyticsService.track).toHaveBeenCalledWith('quote_shared'));
    expect(downloadEventPDF).toHaveBeenCalledWith('event-1', 'budget');
  });

  it('does not record quote_shared when the budget PDF fails', async () => {
    vi.mocked(downloadEventPDF).mockRejectedValue(new Error('boom'));
    renderMenu();

    fireEvent.click(screen.getByRole('button', { name: 'common:actions.more' }));
    fireEvent.click(screen.getByRole('menuitem', { name: 'events:summary.actions.budget' }));

    await waitFor(() => expect(downloadEventPDF).toHaveBeenCalled());
    expect(analyticsService.track).not.toHaveBeenCalled();
  });
});
