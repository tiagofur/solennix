import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { onboardingService, type StarterVertical } from '@/services/onboardingService';
import { queryKeys } from './queryKeys';
import { useToast } from '@/hooks/useToast';
import { logError, getErrorMessage } from '@/lib/errorHandler';

export function useStarterCatalogs(enabled: boolean) {
  return useQuery({
    queryKey: ['onboarding', 'starter-catalogs'] as const,
    queryFn: () => onboardingService.getStarterCatalogs(),
    enabled,
    staleTime: Infinity,
  });
}

export function useApplyStarterCatalog() {
  const queryClient = useQueryClient();
  const { addToast } = useToast();
  const { t } = useTranslation('common');

  return useMutation({
    mutationKey: ['onboarding', 'starter-catalog'],
    mutationFn: (vertical: StarterVertical) => onboardingService.applyStarterCatalog(vertical),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: queryKeys.products.all });
      queryClient.invalidateQueries({ queryKey: queryKeys.planLimits });
      addToast(t('onboarding.starter.applied'), 'success');
    },
    onError: (error) => {
      logError('Error applying starter catalog', error);
      addToast(getErrorMessage(error, t('onboarding.starter.error')), 'error');
    },
  });
}
