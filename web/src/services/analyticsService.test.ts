import { describe, it, expect, vi, beforeEach } from 'vitest';
import { analyticsService } from './analyticsService';
import { api } from '@/lib/api';

vi.mock('@/lib/api', () => ({
  api: { get: vi.fn(), post: vi.fn() },
}));

describe('analyticsService', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('track posts the event name and swallows failures', async () => {
    vi.mocked(api.post).mockRejectedValue(new Error('offline'));
    expect(() => analyticsService.track('quick_quote_exported')).not.toThrow();
    expect(api.post).toHaveBeenCalledWith('/analytics/events', { name: 'quick_quote_exported' });
    await Promise.resolve();
  });

  it('getActivationReport passes the number of weeks', async () => {
    vi.mocked(api.get).mockResolvedValue({ funnel: {}, by_vertical: [], cohorts: [] });
    await analyticsService.getActivationReport(4);
    expect(api.get).toHaveBeenCalledWith('/admin/analytics/activation', { weeks: '4' });
  });
});
