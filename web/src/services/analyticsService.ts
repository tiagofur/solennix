import { api } from '../lib/api';
import type { components } from '../types/api';

export type ProductEventName = components['schemas']['ProductEventName'];
export type ActivationReport = components['schemas']['ActivationReport'];

export const analyticsService = {
  /**
   * First-party activation beacon for actions that leave no row elsewhere
   * (quick quote PDF, sharing a portal link). Fire-and-forget: a failed
   * beacon must never affect the user.
   */
  track(name: ProductEventName): void {
    api.post('/analytics/events', { name }).catch(() => undefined);
  },
  getActivationReport(weeks = 8): Promise<ActivationReport> {
    return api.get<ActivationReport>('/admin/analytics/activation', { weeks: String(weeks) });
  },
};
