import React, { useState } from 'react';
import { Link } from 'react-router-dom';
import { useTranslation } from 'react-i18next';
import { Loader2, Sparkles } from 'lucide-react';
import { useApplyStarterCatalog, useStarterCatalogs } from '@/hooks/queries/useOnboardingQueries';
import type { StarterVertical } from '@/services/onboardingService';
import { formatCurrency } from '@/lib/finance';

/**
 * First onboarding step: pick a business vertical and load a small, editable
 * example catalog, so the organizer can build a first quote right away instead
 * of facing an empty catalog.
 */
export const StarterCatalogPicker: React.FC = () => {
  const { t } = useTranslation('common');
  const { data, isLoading, isError } = useStarterCatalogs(true);
  const applyMutation = useApplyStarterCatalog();
  const [selected, setSelected] = useState<StarterVertical | null>(null);

  if (isError) return null;

  const catalogs = data?.catalogs ?? [];
  const active = catalogs.find((c) => c.vertical === selected) ?? null;

  return (
    <section
      aria-labelledby="starter-catalog-title"
      className="rounded-xl border border-primary/30 bg-card p-5 mb-6"
    >
      <div className="flex items-start gap-3 mb-4">
        <div className="p-2 rounded-md bg-primary-light text-primary dark:bg-primary/10" aria-hidden="true">
          <Sparkles className="h-5 w-5" />
        </div>
        <div>
          <h3 id="starter-catalog-title" className="font-semibold text-text">
            {t('onboarding.starter.title')}
          </h3>
          <p className="text-sm text-text-secondary mt-0.5">{t('onboarding.starter.subtitle')}</p>
        </div>
      </div>

      {isLoading ? (
        <div className="flex justify-center py-6" role="status" aria-label={t('action.loading')}>
          <Loader2 className="h-5 w-5 animate-spin text-primary" aria-hidden="true" />
        </div>
      ) : (
        <>
          <div
            role="radiogroup"
            aria-label={t('onboarding.starter.vertical_label')}
            className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-5 gap-2 mb-4"
          >
            {catalogs.map((c) => {
              const isSelected = c.vertical === selected;
              return (
                <button
                  key={c.vertical}
                  type="button"
                  role="radio"
                  aria-checked={isSelected}
                  onClick={() => setSelected(c.vertical)}
                  className={`text-left rounded-lg border p-3 min-h-11 transition-colors ${
                    isSelected
                      ? 'border-primary bg-primary/10'
                      : 'border-border bg-surface hover:border-primary/50'
                  }`}
                >
                  <span className="block text-sm font-semibold text-text">{c.label}</span>
                  <span className="block text-xs text-text-secondary mt-0.5">{c.description}</span>
                </button>
              );
            })}
          </div>

          {active && (
            <div className="rounded-lg bg-surface-alt p-4 mb-4">
              <p className="text-xs font-medium text-text-secondary mb-2">
                {t('onboarding.starter.preview', { count: active.products.length })}
              </p>
              <ul className="grid grid-cols-1 md:grid-cols-2 gap-x-6 gap-y-1">
                {active.products.map((p) => (
                  <li key={p.name} className="flex justify-between gap-3 text-sm">
                    <span className="text-text truncate" title={p.name}>{p.name}</span>
                    {data?.prices_included && (
                      <span className="text-text-secondary tabular-nums shrink-0">
                        {formatCurrency(p.base_price, data.currency || 'MXN')}
                      </span>
                    )}
                  </li>
                ))}
              </ul>
              <p className="text-xs text-text-tertiary mt-3">
                {data?.prices_included
                  ? t('onboarding.starter.prices_hint')
                  : t('onboarding.starter.no_prices_hint')}
              </p>
            </div>
          )}

          <div className="flex flex-col sm:flex-row sm:items-center gap-3">
            <button
              type="button"
              disabled={!selected || applyMutation.isPending}
              onClick={() => selected && applyMutation.mutate(selected)}
              className="inline-flex items-center justify-center gap-2 rounded-xl bg-primary text-primary-foreground px-4 py-2.5 min-h-11 font-medium hover:opacity-90 transition-opacity disabled:opacity-50"
            >
              {applyMutation.isPending && <Loader2 className="h-4 w-4 animate-spin" aria-hidden="true" />}
              {t('onboarding.starter.apply')}
            </button>
            <Link to="/products/new" className="text-sm text-primary hover:underline">
              {t('onboarding.starter.skip')}
            </Link>
          </div>
        </>
      )}
    </section>
  );
};
