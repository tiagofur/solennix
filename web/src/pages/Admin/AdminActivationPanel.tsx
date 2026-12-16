import { RefreshCw } from "lucide-react";
import { useTranslation } from "react-i18next";
import { useAdminActivation } from "@/hooks/queries/useAdminQueries";
import type { ActivationReport } from "@/services/analyticsService";

type FunnelKey = Exclude<keyof ActivationReport["funnel"], "window_days" | "shared_within_7d">;

const FUNNEL_STEPS: FunnelKey[] = [
  "registered",
  "catalog_ready",
  "first_quote",
  "quote_shared",
  "client_viewed",
  "event_confirmed",
  "payment_logged",
];

/** Share of `part` over `total` as a whole percentage; null when total is 0. */
function percent(part: number, total: number): number | null {
  if (total <= 0) return null;
  return Math.round((part / total) * 100);
}

function formatPercent(value: number | null): string {
  return value === null ? "—" : `${value}%`;
}

/** Background intensity for a retention cell (0–100 %). */
function cellStyle(value: number | null): React.CSSProperties | undefined {
  if (value === null) return undefined;
  const alpha = 0.08 + (Math.min(value, 100) / 100) * 0.5;
  return { backgroundColor: `color-mix(in srgb, var(--color-primary) ${Math.round(alpha * 100)}%, transparent)` };
}

export function AdminActivationPanel() {
  const { t } = useTranslation(["admin"]);
  const { data, isLoading, isError } = useAdminActivation(8);

  if (isLoading) {
    return (
      <div className="bg-card rounded-2xl border border-border p-6 shadow-sm flex justify-center">
        <RefreshCw className="h-6 w-6 animate-spin text-text-tertiary" aria-hidden="true" />
      </div>
    );
  }
  if (isError || !data) {
    return (
      <div className="bg-card rounded-2xl border border-border p-6 shadow-sm text-sm text-text-secondary">
        {t("admin:activation.error")}
      </div>
    );
  }

  const { funnel, by_vertical: byVertical, cohorts } = data;
  const maxFollowUps = Math.max(0, ...cohorts.map((c) => c.active.length));

  return (
    <section className="space-y-4" aria-labelledby="admin-activation-title">
      <div className="flex flex-wrap items-end justify-between gap-2">
        <div>
          <h2 id="admin-activation-title" className="text-lg font-bold text-text">
            {t("admin:activation.title")}
          </h2>
          <p className="text-sm text-text-secondary">
            {t("admin:activation.subtitle", { days: funnel.window_days })}
          </p>
        </div>
        <div className="bg-primary/10 rounded-xl px-4 py-2 text-right">
          <p className="text-xs text-text-secondary">{t("admin:activation.target")}</p>
          <p className="text-2xl font-black text-text">
            {formatPercent(percent(funnel.shared_within_7d, funnel.registered))}
          </p>
        </div>
      </div>

      <div className="grid grid-cols-1 xl:grid-cols-2 gap-4">
        <div className="bg-card rounded-2xl border border-border p-6 shadow-sm">
          <h3 className="text-base font-semibold text-text mb-4">{t("admin:activation.funnel_title")}</h3>
          <ol className="space-y-3">
            {FUNNEL_STEPS.map((step) => {
              const count = funnel[step];
              const pct = percent(count, funnel.registered);
              return (
                <li key={step}>
                  <div className="flex justify-between text-sm">
                    <span className="text-text">{t(`admin:activation.steps.${step}`)}</span>
                    <span className="text-text-secondary tabular-nums">
                      {count} · {formatPercent(pct)}
                    </span>
                  </div>
                  <div className="h-2 mt-1 rounded-full bg-primary/10 overflow-hidden">
                    <div className="h-full rounded-full bg-primary" style={{ width: `${pct ?? 0}%` }} />
                  </div>
                </li>
              );
            })}
          </ol>
        </div>

        <div className="bg-card rounded-2xl border border-border p-6 shadow-sm overflow-x-auto">
          <h3 className="text-base font-semibold text-text mb-4">{t("admin:activation.vertical_title")}</h3>
          <table className="w-full text-sm">
            <thead>
              <tr className="text-left text-text-secondary">
                <th className="py-1 font-medium">{t("admin:activation.vertical")}</th>
                <th className="py-1 font-medium text-right">{t("admin:activation.steps.registered")}</th>
                <th className="py-1 font-medium text-right">{t("admin:activation.shared_7d")}</th>
                <th className="py-1 font-medium text-right">{t("admin:activation.steps.event_confirmed")}</th>
              </tr>
            </thead>
            <tbody>
              {byVertical.map((row) => (
                <tr key={row.vertical} className="border-t border-border">
                  <td className="py-2 text-text">
                    {t(`admin:activation.verticals.${row.vertical}`, { defaultValue: row.vertical })}
                  </td>
                  <td className="py-2 text-right tabular-nums">{row.registered}</td>
                  <td className="py-2 text-right tabular-nums">
                    {formatPercent(percent(row.shared_within_7d, row.registered))}
                  </td>
                  <td className="py-2 text-right tabular-nums">
                    {formatPercent(percent(row.event_confirmed, row.registered))}
                  </td>
                </tr>
              ))}
              {byVertical.length === 0 && (
                <tr>
                  <td colSpan={4} className="py-4 text-center text-text-secondary">
                    {t("admin:activation.empty")}
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        </div>
      </div>

      <div className="bg-card rounded-2xl border border-border p-6 shadow-sm overflow-x-auto">
        <h3 className="text-base font-semibold text-text">{t("admin:activation.cohorts_title")}</h3>
        <p className="text-xs text-text-tertiary mb-4">{t("admin:activation.cohorts_help")}</p>
        <table className="w-full text-sm">
          <thead>
            <tr className="text-left text-text-secondary">
              <th className="py-1 font-medium">{t("admin:activation.cohort_week")}</th>
              <th className="py-1 font-medium text-right">{t("admin:activation.cohort_size")}</th>
              {Array.from({ length: maxFollowUps }, (_, k) => (
                <th key={k} className="py-1 font-medium text-center">
                  {t("admin:activation.week_n", { n: k + 1 })}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {cohorts.map((cohort) => (
              <tr key={cohort.week_start} className="border-t border-border">
                <td className="py-2 text-text tabular-nums">{cohort.week_start}</td>
                <td className="py-2 text-right tabular-nums">{cohort.size}</td>
                {Array.from({ length: maxFollowUps }, (_, k) => {
                  const active = cohort.active[k];
                  const pct = active === null || active === undefined ? null : percent(active, cohort.size);
                  return (
                    <td key={k} className="py-2 text-center tabular-nums" style={cellStyle(pct)}>
                      {active === null || active === undefined ? "" : formatPercent(pct)}
                    </td>
                  );
                })}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </section>
  );
}
