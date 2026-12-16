import { api } from '../lib/api';
import type { components } from '../types/api';

export type StarterVertical = components['schemas']['StarterVertical'];
export type StarterCatalog = components['schemas']['StarterCatalog'];

export interface StarterCatalogsResponse {
  currency: string;
  /** False when the organizer's currency is not MXN: products come with price 0. */
  prices_included: boolean;
  catalogs: StarterCatalog[];
}

export const onboardingService = {
  getStarterCatalogs(): Promise<StarterCatalogsResponse> {
    return api.get<StarterCatalogsResponse>('/onboarding/starter-catalogs');
  },
  applyStarterCatalog(vertical: StarterVertical): Promise<{ vertical: StarterVertical; products: unknown[] }> {
    return api.post('/onboarding/starter-catalog', { vertical });
  },
};
