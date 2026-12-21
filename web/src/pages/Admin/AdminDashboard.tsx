import React, { useMemo } from "react";
import { Link } from "react-router-dom";
import {
  Users,
  Calendar,
  ShoppingBag,
  TrendingUp,
  TrendingDown,
  Activity,
  Percent,
  Crown,
  Shield,
  ArrowRight,
  RefreshCw,
  XCircle,
  UserPlus,
  CreditCard,
  ClipboardCheck,
  LockOpen,
} from "lucide-react";
import {
  ResponsiveContainer,
  PieChart,
  Pie,
  Cell,
  Tooltip,
  BarChart,
  Bar,
  XAxis,
  YAxis,
  CartesianGrid,
} from "recharts";
import { useTranslation } from "react-i18next";
import { useQueryClient } from "@tanstack/react-query";
import { useAdminStats, useAdminSubscriptions, useAdminUsers } from "@/hooks/queries/useAdminQueries";
import { AdminActivationPanel } from "./AdminActivationPanel";
import { AdminAuditLogSection } from "@/components/AdminAuditLogSection";
import { queryKeys } from "@/hooks/queries/queryKeys";
import clsx from "clsx";

export const AdminDashboard: React.FC = () => {
  const { t } = useTranslation(["admin"]);
  const qc = useQueryClient();
  const { data: stats = null, isLoading: statsLoading, error: statsError } = useAdminStats();
  const { data: subs = null } = useAdminSubscriptions();
  const { data: usersData = [] } = useAdminUsers();

  const loading = statsLoading;
  const error = statsError ? t("admin:dashboard.errors.loading_stats") : null;

  const topUsers = useMemo(() => {
    const sorted = [...usersData].sort(
      (a, b) =>
        b.events_count + b.clients_count + b.products_count -
        (a.events_count + a.clients_count + a.products_count),
    );
    return sorted.slice(0, 5);
  }, [usersData]);

  // Derived metrics — sum every paid tier. Legacy 'premium' rows are
  // included so pre-migration-037 data still counts as paid; expected 0 in
  // practice.
  const paidUsers =
    (stats?.pro_users ?? 0) +
    (stats?.business_users ?? 0) +
    (stats?.premium_users ?? 0);
  const conversionRate =
    stats && stats.total_users > 0
      ? ((paidUsers / stats.total_users) * 100).toFixed(1)
      : "0.0";
  const avgEventsPerUser =
    stats && stats.total_users > 0
      ? (stats.total_events / stats.total_users).toFixed(1)
      : "0.0";
  // Period churn (30d): canceled_last_30 / (active + canceled_last_30).
  // Falls back to lifetime only if the new field is missing (old backends).
  const canceled30 = subs?.canceled_last_30_days;
  const churnRate =
    canceled30 != null && subs
      ? subs.total_active + canceled30 > 0
        ? ((canceled30 / (subs.total_active + canceled30)) * 100).toFixed(1)
        : "0.0"
      : subs && subs.total_active + subs.total_canceled > 0
        ? (
            (subs.total_canceled / (subs.total_active + subs.total_canceled)) *
            100
          ).toFixed(1)
        : "0.0";

  const planDistribution = stats
    ? [
        {
          name: t("admin:users.filters.basic"),
          value: stats.basic_users,
          color: "var(--color-text-tertiary)",
        },
        { name: t("admin:users.filters.pro"), value: stats.pro_users, color: "var(--color-primary)" },
        {
          name: t("admin:users.filters.business"),
          value: stats.business_users,
          color: "var(--color-info)",
        },
        // Legacy 'premium' rows are hidden when zero so the chart stays clean.
        {
          name: "Premium (legacy)",
          value: stats.premium_users,
          color: "var(--color-warning)",
        },
      ].filter((d) => d.value > 0)
    : [];

  const signupData = stats
    ? [
        {
          name: t("admin:dashboard.charts.today"),
          value: stats.new_users_today,
          color: "var(--color-success)",
        },
        {
          name: t("admin:dashboard.charts.week"),
          value: stats.new_users_week,
          color: "var(--color-info)",
        },
        {
          name: t("admin:dashboard.charts.month"),
          value: stats.new_users_month,
          color: "var(--color-warning)",
        },
      ]
    : [];

  const platformRegistrations = useMemo(() => {
    if (!stats || !stats.registrations_by_platform) return [];
    const colors: Record<string, string> = {
      web: "var(--color-primary)",
      ios: "var(--color-success)",
      android: "var(--color-info)",
      unknown: "var(--color-text-tertiary)",
    };
    return Object.entries(stats.registrations_by_platform).map(([key, val]) => ({
      name: key.toUpperCase(),
      value: val,
      color: colors[key] || "var(--color-text-tertiary)",
    }));
  }, [stats]);

  const platformActiveUsers = useMemo(() => {
    if (!stats || !stats.active_users_by_platform) return [];
    const colors: Record<string, string> = {
      web: "var(--color-primary)",
      ios: "var(--color-success)",
      android: "var(--color-info)",
      unknown: "var(--color-text-tertiary)",
    };
    return Object.entries(stats.active_users_by_platform).map(([key, val]) => ({
      name: key.toUpperCase(),
      value: val,
      color: colors[key] || "var(--color-text-tertiary)",
    }));
  }, [stats]);

  const platformUsageIntensity = useMemo(() => {
    if (!stats || !stats.interactions_by_platform || !stats.active_users_by_platform) return [];
    const platforms = ["web", "ios", "android"];
    return platforms.map(plat => {
      const active = stats.active_users_by_platform?.[plat] ?? 0;
      const interactions = stats.interactions_by_platform?.[plat] ?? 0;
      const intensity = active > 0 ? parseFloat((interactions / active).toFixed(1)) : 0;
      return {
        name: plat.toUpperCase(),
        interactions: interactions,
        intensity: intensity,
      };
    });
  }, [stats]);

  const getPlanBadge = (plan: string) => {
    const styles: Record<string, string> = {
      basic: "bg-surface-alt text-text-secondary",
      pro: "bg-primary/10 text-primary",
      business: "bg-primary/15 text-primary-dark",
      // Legacy rows render with the same palette as 'pro' since they are
      // treated as a paid-tier alias (never surfaced as "Premium" elsewhere).
      premium: "bg-primary/10 text-primary",
    };
    // Legacy 'premium' rows display as "Pro" — never render the word "Premium".
    const labels: Record<string, string> = {
      basic: t("admin:users.filters.basic"),
      pro: t("admin:users.filters.pro"),
      business: t("admin:users.filters.business"),
      premium: t("admin:users.filters.pro"),
    };
    const isPaid = plan === "pro" || plan === "business" || plan === "premium";
    return (
      <span
        className={clsx(
          "inline-flex items-center gap-1 px-2 py-0.5 rounded-full text-xs font-semibold shrink-0",
          styles[plan] || styles.basic,
        )}
      >
        {isPaid && <Crown className="h-3 w-3" />}
        {labels[plan] || plan}
      </span>
    );
  };

  return (
    <div className="space-y-6">
      {/* Header */}
      <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-4">
        <div className="flex items-center gap-3">
          <div className="h-10 w-10 bg-linear-to-br from-primary to-primary-dark rounded-2xl flex items-center justify-center text-white shadow-lg shadow-primary/20">
            <Shield className="h-5 w-5" aria-hidden="true" />
          </div>
          <div>
            <h1 className="text-2xl font-bold text-text">
              {t("admin:dashboard.title")}
            </h1>
            <p className="text-sm text-text-secondary">
              {t("admin:dashboard.subtitle")}
            </p>
          </div>
        </div>
        <div className="flex flex-wrap gap-2">
          <Link
            to="/admin/listing-moderation"
            className="inline-flex items-center px-4 py-2 rounded-full text-sm font-medium text-primary border border-primary/30 bg-primary/5 hover:bg-primary/10 transition-colors"
          >
            <ClipboardCheck className="h-4 w-4 mr-1" />
            {t("admin:dashboard.actions.moderation", { defaultValue: "Listings" })}
          </Link>
          <Link
            to="/admin/unlock-requests"
            className="inline-flex items-center px-4 py-2 rounded-full text-sm font-medium text-primary border border-primary/30 bg-primary/5 hover:bg-primary/10 transition-colors"
          >
            <LockOpen className="h-4 w-4 mr-1" />
            {t("admin:unlock_requests.nav")}
          </Link>
          <Link
            to="/admin/users"
            className="inline-flex items-center px-4 py-2 rounded-full text-sm font-medium text-white bg-primary hover:bg-primary-dark transition-colors shadow-sm"
          >
            {t("admin:dashboard.actions.manage_users")} <ArrowRight className="h-4 w-4 ml-1" />
          </Link>
          <button
            type="button"
            onClick={() => qc.invalidateQueries({ queryKey: queryKeys.admin.stats })}
            className="p-2 text-text-secondary hover:text-primary transition-colors"
            aria-label={t("admin:dashboard.actions.reload_stats")}
          >
            <RefreshCw
              className={clsx("h-5 w-5", loading && "animate-spin")}
              aria-hidden="true"
            />
          </button>
        </div>
      </div>

      {error && (
        <div
          className="bg-error/5 border-l-4 border-error p-4 rounded-r-xl"
          role="alert"
        >
          <p className="text-sm text-error">{error}</p>
        </div>
      )}

      {/* Engagement + visitor analytics (slice 1) */}
      <div className="grid grid-cols-2 md:grid-cols-3 xl:grid-cols-5 gap-4">
        <div className="bg-card rounded-2xl border border-border p-5 shadow-sm">
          <p className="text-xs text-text-secondary uppercase tracking-wide">{t("admin:dashboard.stats.dau")}</p>
          <p className="text-3xl font-black text-text mt-1">{loading ? "..." : (stats?.dau ?? 0)}</p>
          <p className="text-[11px] text-text-tertiary mt-1">{t("admin:dashboard.stats.dau_help")}</p>
        </div>
        <div className="bg-card rounded-2xl border border-border p-5 shadow-sm">
          <p className="text-xs text-text-secondary uppercase tracking-wide">{t("admin:dashboard.stats.wau")}</p>
          <p className="text-3xl font-black text-text mt-1">{loading ? "..." : (stats?.wau ?? 0)}</p>
          <p className="text-[11px] text-text-tertiary mt-1">{t("admin:dashboard.stats.wau_help")}</p>
        </div>
        <div className="bg-card rounded-2xl border border-border p-5 shadow-sm">
          <p className="text-xs text-text-secondary uppercase tracking-wide">{t("admin:dashboard.stats.mau")}</p>
          <p className="text-3xl font-black text-text mt-1">{loading ? "..." : (stats?.mau ?? 0)}</p>
          <p className="text-[11px] text-text-tertiary mt-1">{t("admin:dashboard.stats.mau_help")}</p>
        </div>
        <div className="bg-card rounded-2xl border border-border p-5 shadow-sm">
          <p className="text-xs text-text-secondary uppercase tracking-wide">{t("admin:dashboard.stats.visitor_views")}</p>
          <p className="text-3xl font-black text-text mt-1">{loading ? "..." : (stats?.visitor_views_last_30d ?? 0)}</p>
          <p className="text-[11px] text-text-tertiary mt-1">{t("admin:dashboard.stats.visitor_help")}</p>
        </div>
        <div className="bg-card rounded-2xl border border-border p-5 shadow-sm col-span-2 md:col-span-1">
          <p className="text-xs text-text-secondary uppercase tracking-wide">{t("admin:dashboard.stats.visitor_unique")}</p>
          <p className="text-3xl font-black text-text mt-1">{loading ? "..." : (stats?.visitor_unique_last_30d ?? 0)}</p>
          <p className="text-[11px] text-text-tertiary mt-1">{t("admin:dashboard.stats.visitor_help")}</p>
        </div>
        <div className="bg-card rounded-2xl border border-border p-5 shadow-sm">
          <p className="text-xs text-text-secondary uppercase tracking-wide">{t("admin:dashboard.stats.landing_views")}</p>
          <p className="text-3xl font-black text-text mt-1">{loading ? "..." : (stats?.landing_views_last_30d ?? 0)}</p>
          <p className="text-[11px] text-text-tertiary mt-1">{t("admin:dashboard.stats.landing_help")}</p>
        </div>
        <div className="bg-card rounded-2xl border border-border p-5 shadow-sm">
          <p className="text-xs text-text-secondary uppercase tracking-wide">{t("admin:dashboard.stats.landing_unique")}</p>
          <p className="text-3xl font-black text-text mt-1">{loading ? "..." : (stats?.landing_unique_last_30d ?? 0)}</p>
          <p className="text-[11px] text-text-tertiary mt-1">{t("admin:dashboard.stats.landing_help")}</p>
        </div>
      </div>

      <div className="grid grid-cols-1 xl:grid-cols-2 gap-4">
        <div className="bg-card shadow-sm border border-border rounded-2xl p-6">
          <h3 className="text-base font-semibold text-text mb-4">
            {t("admin:dashboard.charts.dau_series_title")}
          </h3>
          <div className="h-56">
            {loading ? (
              <div className="h-full flex items-center justify-center">
                <RefreshCw className="h-8 w-8 animate-spin text-text-tertiary" />
              </div>
            ) : (stats?.dau_by_day?.length ?? 0) > 0 ? (
              <ResponsiveContainer width="100%" height="100%" minWidth={1} minHeight={1}>
                <BarChart data={stats?.dau_by_day?.map((d) => ({ name: d.date.slice(5), value: d.count })) ?? []}>
                  <CartesianGrid strokeDasharray="3 3" vertical={false} stroke="var(--color-border)" opacity={0.5} />
                  <XAxis dataKey="name" tick={{ fill: "var(--color-text-tertiary)", fontSize: 10 }} interval="preserveStartEnd" />
                  <YAxis allowDecimals={false} tick={{ fill: "var(--color-text-tertiary)", fontSize: 12 }} />
                  <Tooltip />
                  <Bar dataKey="value" fill="var(--color-primary)" radius={[4, 4, 0, 0]} name="DAU" />
                </BarChart>
              </ResponsiveContainer>
            ) : (
              <div className="h-full flex items-center justify-center text-text-secondary text-sm">
                {t("admin:dashboard.charts.no_data")}
              </div>
            )}
          </div>
        </div>
        <div className="bg-card shadow-sm border border-border rounded-2xl p-6">
          <h3 className="text-base font-semibold text-text mb-4">
            {t("admin:dashboard.charts.visitor_series_title")}
          </h3>
          <div className="h-56">
            {loading ? (
              <div className="h-full flex items-center justify-center">
                <RefreshCw className="h-8 w-8 animate-spin text-text-tertiary" />
              </div>
            ) : (stats?.visitor_views_by_day?.length ?? 0) > 0 ? (
              <ResponsiveContainer width="100%" height="100%" minWidth={1} minHeight={1}>
                <BarChart
                  data={stats?.visitor_views_by_day?.map((d) => ({ name: d.date.slice(5), value: d.count })) ?? []}
                >
                  <CartesianGrid strokeDasharray="3 3" vertical={false} stroke="var(--color-border)" opacity={0.5} />
                  <XAxis dataKey="name" tick={{ fill: "var(--color-text-tertiary)", fontSize: 10 }} interval="preserveStartEnd" />
                  <YAxis allowDecimals={false} tick={{ fill: "var(--color-text-tertiary)", fontSize: 12 }} />
                  <Tooltip />
                  <Bar dataKey="value" fill="var(--color-info)" radius={[4, 4, 0, 0]} name="Views" />
                </BarChart>
              </ResponsiveContainer>
            ) : (
              <div className="h-full flex items-center justify-center text-text-secondary text-sm">
                {t("admin:dashboard.charts.no_data")}
              </div>
            )}
          </div>
        </div>
      </div>

      {/* Slice 2: landing + device + country */}
      <div className="grid grid-cols-1 xl:grid-cols-3 gap-4">
        <div className="bg-card shadow-sm border border-border rounded-2xl p-6 xl:col-span-1">
          <h3 className="text-base font-semibold text-text mb-4">
            {t("admin:dashboard.charts.landing_series_title")}
          </h3>
          <div className="h-56">
            {loading ? (
              <div className="h-full flex items-center justify-center">
                <RefreshCw className="h-8 w-8 animate-spin text-text-tertiary" />
              </div>
            ) : (stats?.landing_views_by_day?.length ?? 0) > 0 ? (
              <ResponsiveContainer width="100%" height="100%" minWidth={1} minHeight={1}>
                <BarChart
                  data={stats?.landing_views_by_day?.map((d) => ({ name: d.date.slice(5), value: d.count })) ?? []}
                >
                  <CartesianGrid strokeDasharray="3 3" vertical={false} stroke="var(--color-border)" opacity={0.5} />
                  <XAxis dataKey="name" tick={{ fill: "var(--color-text-tertiary)", fontSize: 10 }} interval="preserveStartEnd" />
                  <YAxis allowDecimals={false} tick={{ fill: "var(--color-text-tertiary)", fontSize: 12 }} />
                  <Tooltip />
                  <Bar dataKey="value" fill="var(--color-success)" radius={[4, 4, 0, 0]} name="Landing" />
                </BarChart>
              </ResponsiveContainer>
            ) : (
              <div className="h-full flex items-center justify-center text-text-secondary text-sm">
                {t("admin:dashboard.charts.no_data")}
              </div>
            )}
          </div>
        </div>
        <div className="bg-card shadow-sm border border-border rounded-2xl p-6">
          <h3 className="text-base font-semibold text-text mb-4">
            {t("admin:dashboard.charts.device_title")}
          </h3>
          <div className="h-56">
            {loading ? (
              <div className="h-full flex items-center justify-center">
                <RefreshCw className="h-8 w-8 animate-spin text-text-tertiary" />
              </div>
            ) : Object.keys(stats?.visitor_by_device ?? {}).length > 0 ? (
              <ResponsiveContainer width="100%" height="100%" minWidth={1} minHeight={1}>
                <BarChart
                  data={Object.entries(stats?.visitor_by_device ?? {}).map(([name, value]) => ({
                    name: name.toUpperCase(),
                    value,
                  }))}
                >
                  <CartesianGrid strokeDasharray="3 3" vertical={false} stroke="var(--color-border)" opacity={0.5} />
                  <XAxis dataKey="name" tick={{ fill: "var(--color-text-tertiary)", fontSize: 11 }} />
                  <YAxis allowDecimals={false} tick={{ fill: "var(--color-text-tertiary)", fontSize: 12 }} />
                  <Tooltip />
                  <Bar dataKey="value" fill="var(--color-warning)" radius={[4, 4, 0, 0]} name="Views" />
                </BarChart>
              </ResponsiveContainer>
            ) : (
              <div className="h-full flex items-center justify-center text-text-secondary text-sm">
                {t("admin:dashboard.charts.no_data")}
              </div>
            )}
          </div>
        </div>
        <div className="bg-card shadow-sm border border-border rounded-2xl p-6">
          <h3 className="text-base font-semibold text-text mb-4">
            {t("admin:dashboard.charts.country_title")}
          </h3>
          <div className="h-56 overflow-y-auto">
            {loading ? (
              <div className="h-full flex items-center justify-center">
                <RefreshCw className="h-8 w-8 animate-spin text-text-tertiary" />
              </div>
            ) : Object.keys(stats?.visitor_by_country ?? {}).length > 0 ? (
              <ul className="space-y-2">
                {Object.entries(stats?.visitor_by_country ?? {})
                  .sort((a, b) => b[1] - a[1])
                  .map(([code, count]) => (
                    <li
                      key={code}
                      className="flex items-center justify-between text-sm border border-border rounded-xl px-3 py-2 bg-surface-alt/40"
                    >
                      <span className="font-semibold text-text tracking-wide">{code}</span>
                      <span className="text-text-secondary tabular-nums">{count}</span>
                    </li>
                  ))}
              </ul>
            ) : (
              <div className="h-full flex items-center justify-center text-text-secondary text-sm">
                {t("admin:dashboard.charts.no_data")}
              </div>
            )}
          </div>
        </div>
      </div>

      <AdminActivationPanel />

      {/* Slice 3: registration funnel */}
      <div className="grid grid-cols-2 md:grid-cols-4 gap-4">
        <div className="bg-card rounded-2xl border border-border p-5 shadow-sm">
          <p className="text-xs text-text-secondary uppercase tracking-wide">{t("admin:dashboard.stats.funnel_register_views")}</p>
          <p className="text-3xl font-black text-text mt-1">{loading ? "..." : (stats?.funnel_register_views_last_30d ?? 0)}</p>
          <p className="text-[11px] text-text-tertiary mt-1">{t("admin:dashboard.stats.funnel_help")}</p>
        </div>
        <div className="bg-card rounded-2xl border border-border p-5 shadow-sm">
          <p className="text-xs text-text-secondary uppercase tracking-wide">{t("admin:dashboard.stats.funnel_registered")}</p>
          <p className="text-3xl font-black text-text mt-1">{loading ? "..." : (stats?.funnel_registered_last_30d ?? 0)}</p>
          <p className="text-[11px] text-text-tertiary mt-1">{t("admin:dashboard.stats.funnel_help")}</p>
        </div>
        <div className="bg-card rounded-2xl border border-border p-5 shadow-sm">
          <p className="text-xs text-text-secondary uppercase tracking-wide">{t("admin:dashboard.stats.funnel_email_verified")}</p>
          <p className="text-3xl font-black text-text mt-1">{loading ? "..." : (stats?.funnel_email_verified_last_30d ?? 0)}</p>
          <p className="text-[11px] text-text-tertiary mt-1">{t("admin:dashboard.stats.funnel_help")}</p>
        </div>
        <div className="bg-card rounded-2xl border border-border p-5 shadow-sm">
          <p className="text-xs text-text-secondary uppercase tracking-wide">{t("admin:dashboard.stats.funnel_first_login")}</p>
          <p className="text-3xl font-black text-text mt-1">{loading ? "..." : (stats?.funnel_first_login_last_30d ?? 0)}</p>
          <p className="text-[11px] text-text-tertiary mt-1">{t("admin:dashboard.stats.funnel_help")}</p>
        </div>
      </div>

      <div className="grid grid-cols-1 xl:grid-cols-3 gap-4">
        <div className="bg-card shadow-sm border border-border rounded-2xl p-6 xl:col-span-2">
          <h3 className="text-base font-semibold text-text mb-4">
            {t("admin:dashboard.charts.funnel_title")}
          </h3>
          <div className="h-56">
            {loading ? (
              <div className="h-full flex items-center justify-center">
                <RefreshCw className="h-8 w-8 animate-spin text-text-tertiary" />
              </div>
            ) : (
              <ResponsiveContainer width="100%" height="100%" minWidth={1} minHeight={1}>
                <BarChart
                  data={[
                    { name: t("admin:dashboard.stats.funnel_register_views"), value: stats?.funnel_register_views_last_30d ?? 0 },
                    { name: t("admin:dashboard.stats.funnel_registered"), value: stats?.funnel_registered_last_30d ?? 0 },
                    { name: t("admin:dashboard.stats.funnel_email_verified"), value: stats?.funnel_email_verified_last_30d ?? 0 },
                    { name: t("admin:dashboard.stats.funnel_first_login"), value: stats?.funnel_first_login_last_30d ?? 0 },
                  ]}
                >
                  <CartesianGrid strokeDasharray="3 3" vertical={false} stroke="var(--color-border)" opacity={0.5} />
                  <XAxis dataKey="name" tick={{ fill: "var(--color-text-tertiary)", fontSize: 11 }} interval={0} />
                  <YAxis allowDecimals={false} tick={{ fill: "var(--color-text-tertiary)", fontSize: 12 }} />
                  <Tooltip />
                  <Bar dataKey="value" fill="var(--color-primary)" radius={[4, 4, 0, 0]} name="Funnel" />
                </BarChart>
              </ResponsiveContainer>
            )}
          </div>
        </div>
        <div className="bg-card shadow-sm border border-border rounded-2xl p-6">
          <h3 className="text-base font-semibold text-text mb-4">
            {t("admin:dashboard.charts.funnel_method_title")}
          </h3>
          <div className="h-56 overflow-y-auto">
            {loading ? (
              <div className="h-full flex items-center justify-center">
                <RefreshCw className="h-8 w-8 animate-spin text-text-tertiary" />
              </div>
            ) : Object.keys(stats?.funnel_registered_by_method ?? {}).length > 0 ? (
              <ul className="space-y-2">
                {Object.entries(stats?.funnel_registered_by_method ?? {})
                  .sort((a, b) => b[1] - a[1])
                  .map(([method, count]) => (
                    <li
                      key={method}
                      className="flex items-center justify-between text-sm border border-border rounded-xl px-3 py-2 bg-surface-alt/40"
                    >
                      <span className="font-semibold text-text tracking-wide capitalize">{method}</span>
                      <span className="text-text-secondary tabular-nums">{count}</span>
                    </li>
                  ))}
              </ul>
            ) : (
              <div className="h-full flex items-center justify-center text-text-secondary text-sm">
                {t("admin:dashboard.charts.no_data")}
              </div>
            )}
          </div>
        </div>
      </div>

      {/* KPI Cards */}
      <div className="grid grid-cols-2 xl:grid-cols-4 gap-4">
        {/* Total Usuarios */}
        <div className="bg-card rounded-2xl border border-border p-5 shadow-sm">
          <div className="flex items-center gap-2 mb-2">
            <Users className="h-4 w-4 text-info" />
            <p className="text-xs text-text-secondary uppercase tracking-wide">
              {t("admin:dashboard.stats.total_users")}
            </p>
          </div>
          <p className="text-3xl font-black text-text">
            {loading ? "..." : (stats?.total_users ?? 0)}
          </p>
          <div className="flex items-center gap-1.5 mt-2 flex-wrap">
            <span className="text-xs bg-success/10 text-success px-1.5 py-0.5 rounded-md flex items-center gap-1">
              <UserPlus className="h-3 w-3" />+
              {loading ? "..." : (stats?.new_users_today ?? 0)} {t("admin:dashboard.stats.new_today")}
            </span>
            <span className="text-xs text-text-secondary">
              +{loading ? "..." : (stats?.new_users_week ?? 0)} {t("admin:dashboard.stats.new_week")}
            </span>
          </div>
        </div>

        {/* Usuarios Pagados */}
        <div
          className={clsx(
            "rounded-2xl border p-5 shadow-sm",
            !loading && parseFloat(conversionRate) >= 20
              ? "bg-primary/5 border-primary/20"
              : "bg-card border-border",
          )}
        >
          <div className="flex items-center gap-2 mb-2">
            <Crown
              className={clsx(
                "h-4 w-4",
                !loading && parseFloat(conversionRate) >= 20
                  ? "text-primary"
                  : "text-text-secondary",
              )}
            />
            <p className="text-xs text-text-secondary uppercase tracking-wide">
              {t("admin:dashboard.stats.paid_users")}
            </p>
          </div>
          <p className="text-3xl font-black text-text">
            {loading ? "..." : paidUsers}
          </p>
          <div className="mt-2">
            <span
              className={clsx(
                "text-xs px-1.5 py-0.5 rounded-md",
                !loading && parseFloat(conversionRate) >= 20
                  ? "bg-primary/10 text-primary"
                  : "bg-surface-alt text-text-secondary",
              )}
            >
              {loading ? "..." : conversionRate}% {t("admin:dashboard.stats.conversion_rate").toLowerCase()}
            </span>
          </div>
        </div>

        {/* Total Eventos */}
        <div className="bg-card rounded-2xl border border-border p-5 shadow-sm">
          <div className="flex items-center gap-2 mb-2">
            <Calendar className="h-4 w-4 text-success" />
            <p className="text-xs text-text-secondary uppercase tracking-wide">
              {t("admin:dashboard.stats.total_events")}
            </p>
          </div>
          <p className="text-3xl font-black text-text">
            {loading ? "..." : (stats?.total_events ?? 0)}
          </p>
          <p className="text-xs text-text-secondary mt-2">
            {loading ? "" : `~${avgEventsPerUser} ${t("admin:dashboard.stats.avg_events").toLowerCase()}`}
          </p>
        </div>

        {/* Clientes / Productos */}
        <div className="bg-card rounded-2xl border border-border p-5 shadow-sm">
          <div className="flex items-center gap-2 mb-2">
            <ShoppingBag className="h-4 w-4 text-primary" />
            <p className="text-xs text-text-secondary uppercase tracking-wide">
              {t("admin:dashboard.stats.clients_products")}
            </p>
          </div>
          <div className="flex items-end gap-1.5">
            <p className="text-3xl font-black text-text">
              {loading ? "..." : (stats?.total_clients ?? 0)}
            </p>
            <span className="text-xl text-text-secondary font-bold mb-0.5">
              /
            </span>
            <p className="text-3xl font-black text-text">
              {loading ? "..." : (stats?.total_products ?? 0)}
            </p>
          </div>
          <p className="text-xs text-text-secondary mt-2">
            {t("admin:dashboard.stats.platform_summary")}
          </p>
        </div>
      </div>

      {/* Platform Health */}
      <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
        <div className="bg-card rounded-2xl border border-border px-5 py-4 shadow-sm flex items-center gap-4">
          <div className="h-10 w-10 rounded-xl bg-primary/10 flex items-center justify-center shrink-0">
            <Percent className="h-5 w-5 text-primary" />
          </div>
          <div>
            <p className="text-xs text-text-secondary uppercase tracking-wide">
              {t("admin:dashboard.stats.conversion_rate")}
            </p>
            <p className="text-2xl font-black text-text mt-0.5">
              {loading ? "..." : `${conversionRate}%`}
            </p>
            <p className="text-xs text-text-secondary">{t("admin:dashboard.stats.conversion_help")}</p>
          </div>
        </div>

        <div className="bg-card rounded-2xl border border-border px-5 py-4 shadow-sm flex items-center gap-4">
          <div className="h-10 w-10 rounded-xl bg-success/10 flex items-center justify-center shrink-0">
            <TrendingUp className="h-5 w-5 text-success" />
          </div>
          <div>
            <p className="text-xs text-text-secondary uppercase tracking-wide">
              {t("admin:dashboard.stats.avg_events")}
            </p>
            <p className="text-2xl font-black text-text mt-0.5">
              {loading ? "..." : avgEventsPerUser}
            </p>
            <p className="text-xs text-text-secondary">{t("admin:dashboard.stats.avg_events_help")}</p>
          </div>
        </div>

        <div
          className={clsx(
            "rounded-2xl border px-5 py-4 shadow-sm flex items-center gap-4",
            !loading && parseFloat(churnRate) > 20
              ? "bg-error/5 border-error/20"
              : "bg-card border-border",
          )}
        >
          <div
            className={clsx(
              "h-10 w-10 rounded-xl flex items-center justify-center shrink-0",
              !loading && parseFloat(churnRate) > 20
                ? "bg-error/10"
                : "bg-surface-alt",
            )}
          >
            <XCircle
              className={clsx(
                "h-5 w-5",
                !loading && parseFloat(churnRate) > 20
                  ? "text-error"
                  : "text-text-secondary",
              )}
            />
          </div>
          <div>
            <p className="text-xs text-text-secondary uppercase tracking-wide">
              {t("admin:dashboard.stats.churn_rate")}
            </p>
            <p
              className={clsx(
                "text-2xl font-black mt-0.5",
                !loading && parseFloat(churnRate) > 20
                  ? "text-error"
                  : "text-text",
              )}
            >
              {loading ? "..." : `${churnRate}%`}
            </p>
            <p className="text-xs text-text-secondary">
              {t("admin:dashboard.stats.churn_help")}
            </p>
          </div>
        </div>
      </div>

      {/* Charts Row */}
      <div className="grid grid-cols-1 xl:grid-cols-3 gap-6">
        {/* Plan Distribution Pie */}
        <div className="bg-card shadow-sm border border-border rounded-2xl p-6">
          <h3 className="text-base font-semibold text-text mb-4">
            {t("admin:dashboard.charts.plans_title")}
          </h3>
          <div className="h-56">
            {loading ? (
              <div className="h-full flex items-center justify-center">
                <RefreshCw className="h-8 w-8 animate-spin text-text-tertiary" />
              </div>
            ) : planDistribution.length > 0 ? (
              <ResponsiveContainer
                width="100%"
                height="100%"
                minWidth={1}
                minHeight={1}
              >
                <PieChart>
                  <Pie
                    data={planDistribution}
                    cx="50%"
                    cy="50%"
                    innerRadius={50}
                    outerRadius={85}
                    paddingAngle={4}
                    dataKey="value"
                    label={({ name, value }) => `${name}: ${value}`}
                  >
                    {planDistribution.map((entry, index) => (
                      <Cell key={`cell-${index}`} fill={entry.color} />
                    ))}
                  </Pie>
                  <Tooltip
                    contentStyle={{
                      borderRadius: "12px",
                      border: "none",
                      boxShadow: "0 10px 15px -3px rgba(0,0,0,0.1)",
                    }}
                  />
                </PieChart>
              </ResponsiveContainer>
            ) : (
              <div className="h-full flex items-center justify-center text-text-secondary text-sm">
                {t("admin:dashboard.charts.no_data")}
              </div>
            )}
          </div>
          <div className="flex justify-center gap-4 mt-2">
            {planDistribution.map((entry) => (
              <div
                key={entry.name}
                className="flex items-center gap-1.5 text-xs text-text-secondary"
              >
                <div
                  className="w-2.5 h-2.5 rounded-full"
                  style={{ backgroundColor: entry.color }}
                />
                {entry.name}:{" "}
                <span className="font-semibold text-text">{entry.value}</span>
              </div>
            ))}
          </div>
        </div>

        {/* Signups Bar Chart */}
        <div className="bg-card shadow-sm border border-border rounded-2xl p-6">
          <h3 className="text-base font-semibold text-text mb-4">
            {t("admin:dashboard.charts.signups_title")}
          </h3>
          <div className="h-56">
            {loading ? (
              <div className="h-full flex items-center justify-center">
                <RefreshCw className="h-8 w-8 animate-spin text-text-tertiary" />
              </div>
            ) : (
              <ResponsiveContainer
                width="100%"
                height="100%"
                minWidth={1}
                minHeight={1}
              >
                <BarChart data={signupData}>
                  <CartesianGrid
                    strokeDasharray="3 3"
                    vertical={false}
                    stroke="var(--color-border)"
                    opacity={0.5}
                  />
                  <XAxis
                    dataKey="name"
                    axisLine={false}
                    tickLine={false}
                    tick={{ fill: "var(--color-text-tertiary)", fontSize: 12 }}
                  />
                  <YAxis
                    axisLine={false}
                    tickLine={false}
                    tick={{ fill: "var(--color-text-tertiary)", fontSize: 12 }}
                    allowDecimals={false}
                  />
                  <Tooltip
                    contentStyle={{
                      borderRadius: "12px",
                      border: "none",
                      boxShadow: "0 10px 15px -3px rgba(0,0,0,0.1)",
                    }}
                  />
                  <Bar dataKey="value" radius={[8, 8, 0, 0]} barSize={48}>
                    {signupData.map((entry, index) => (
                      <Cell key={`cell-${index}`} fill={entry.color} />
                    ))}
                  </Bar>
                </BarChart>
              </ResponsiveContainer>
            )}
          </div>
        </div>

        {/* Subscription Status */}
        <div className="bg-card shadow-sm border border-border rounded-2xl p-6">
          <h3 className="text-base font-semibold text-text mb-4 flex items-center gap-2">
            <CreditCard className="h-5 w-5 text-primary" aria-hidden="true" />
            {t("admin:dashboard.charts.subscriptions_title")}
          </h3>
          {loading ? (
            <div className="h-56 flex items-center justify-center">
              <RefreshCw className="h-8 w-8 animate-spin text-text-tertiary" />
            </div>
          ) : subs ? (
            <div className="space-y-4">
              <div className="grid grid-cols-2 gap-3">
                <div className="bg-success/5 border border-success/20 rounded-2xl p-4 text-center">
                  <div className="text-2xl font-bold text-success">
                    {subs.total_active}
                  </div>
                  <div className="text-xs text-text-secondary mt-1">
                    {t("admin:dashboard.subscriptions.active")}
                  </div>
                </div>
                <div className="bg-error/5 border border-error/20 rounded-2xl p-4 text-center">
                  <div className="text-2xl font-bold text-error">
                    {subs.total_canceled}
                  </div>
                  <div className="text-xs text-text-secondary mt-1">
                    {t("admin:dashboard.subscriptions.canceled")}
                  </div>
                </div>
                <div className="bg-info/5 border border-info/20 rounded-2xl p-4 text-center">
                  <div className="text-2xl font-bold text-info">
                    {subs.total_trialing}
                  </div>
                  <div className="text-xs text-text-secondary mt-1">{t("admin:dashboard.subscriptions.trial")}</div>
                </div>
                <div className="bg-warning/5 border border-warning/20 rounded-2xl p-4 text-center">
                  <div className="text-2xl font-bold text-warning">
                    {subs.total_past_due}
                  </div>
                  <div className="text-xs text-text-secondary mt-1">
                    {t("admin:dashboard.subscriptions.past_due")}
                  </div>
                </div>
              </div>
              <div className="pt-3 border-t border-border">
                <h4 className="text-xs font-medium text-text-secondary uppercase tracking-wider mb-3">
                  {t("admin:dashboard.subscriptions.by_provider")}
                </h4>
                <div className="space-y-2">
                  {[
                    {
                      name: "Stripe",
                      count: subs.stripe_count,
                      color: "bg-info",
                    },
                    {
                      name: "Apple",
                      count: subs.apple_count,
                      color: "bg-text",
                    },
                    {
                      name: "Google",
                      count: subs.google_count,
                      color: "bg-success",
                    },
                  ].map((p) => (
                    <div
                      key={p.name}
                      className="flex items-center justify-between text-sm"
                    >
                      <div className="flex items-center gap-2">
                        <div className={`w-2 h-2 rounded-full ${p.color}`} />
                        <span className="text-text-secondary">{p.name}</span>
                      </div>
                      <span className="font-semibold text-text">{p.count}</span>
                    </div>
                  ))}
                </div>
              </div>
            </div>
          ) : (
            <div className="h-56 flex items-center justify-center text-text-secondary text-sm">
              {t("admin:dashboard.subscriptions.no_data")}
            </div>
          )}
        </div>
      </div>

      {/* Platform Analytics Row */}
      <div className="grid grid-cols-1 xl:grid-cols-3 gap-6">
        {/* Registrations by Platform */}
        <div className="bg-card shadow-sm border border-border rounded-2xl p-6">
          <h3 className="text-base font-semibold text-text mb-4">
            {t("admin:dashboard.charts.platform_registrations_title", { defaultValue: "Registros por Plataforma" })}
          </h3>
          <div className="h-56">
            {loading ? (
              <div className="h-full flex items-center justify-center">
                <RefreshCw className="h-8 w-8 animate-spin text-text-tertiary" />
              </div>
            ) : platformRegistrations.length > 0 ? (
              <ResponsiveContainer width="100%" height="100%" minWidth={1} minHeight={1}>
                <PieChart>
                  <Pie
                    data={platformRegistrations}
                    cx="50%"
                    cy="50%"
                    innerRadius={50}
                    outerRadius={85}
                    paddingAngle={4}
                    dataKey="value"
                    label={({ name, value }) => `${name}: ${value}`}
                  >
                    {platformRegistrations.map((entry, index) => (
                      <Cell key={`cell-${index}`} fill={entry.color} />
                    ))}
                  </Pie>
                  <Tooltip
                    contentStyle={{
                      borderRadius: "12px",
                      border: "none",
                      boxShadow: "0 10px 15px -3px rgba(0,0,0,0.1)",
                    }}
                  />
                </PieChart>
              </ResponsiveContainer>
            ) : (
              <div className="h-full flex items-center justify-center text-text-secondary text-sm">
                {t("admin:dashboard.charts.no_data")}
              </div>
            )}
          </div>
          <div className="flex justify-center gap-4 mt-2">
            {platformRegistrations.map((entry) => (
              <div
                key={entry.name}
                className="flex items-center gap-1.5 text-xs text-text-secondary"
              >
                <div
                  className="w-2.5 h-2.5 rounded-full"
                  style={{ backgroundColor: entry.color }}
                />
                {entry.name}:{" "}
                <span className="font-semibold text-text">{entry.value}</span>
              </div>
            ))}
          </div>
        </div>

        {/* MAU (Active Users) by Platform */}
        <div className="bg-card shadow-sm border border-border rounded-2xl p-6">
          <h3 className="text-base font-semibold text-text mb-4">
            {t("admin:dashboard.charts.platform_active_title", { defaultValue: "Usuarios Activos Mensuales (MAU)" })}
          </h3>
          <div className="h-56">
            {loading ? (
              <div className="h-full flex items-center justify-center">
                <RefreshCw className="h-8 w-8 animate-spin text-text-tertiary" />
              </div>
            ) : platformActiveUsers.length > 0 ? (
              <ResponsiveContainer width="100%" height="100%" minWidth={1} minHeight={1}>
                <BarChart data={platformActiveUsers}>
                  <CartesianGrid strokeDasharray="3 3" vertical={false} stroke="var(--color-border)" opacity={0.5} />
                  <XAxis
                    dataKey="name"
                    axisLine={false}
                    tickLine={false}
                    tick={{ fill: "var(--color-text-tertiary)", fontSize: 12 }}
                  />
                  <YAxis
                    axisLine={false}
                    tickLine={false}
                    tick={{ fill: "var(--color-text-tertiary)", fontSize: 12 }}
                    allowDecimals={false}
                  />
                  <Tooltip
                    contentStyle={{
                      borderRadius: "12px",
                      border: "none",
                      boxShadow: "0 10px 15px -3px rgba(0,0,0,0.1)",
                    }}
                  />
                  <Bar dataKey="value" radius={[8, 8, 0, 0]} barSize={48}>
                    {platformActiveUsers.map((entry, index) => (
                      <Cell key={`cell-${index}`} fill={entry.color} />
                    ))}
                  </Bar>
                </BarChart>
              </ResponsiveContainer>
            ) : (
              <div className="h-full flex items-center justify-center text-text-secondary text-sm">
                {t("admin:dashboard.charts.no_data")}
              </div>
            )}
          </div>
          <div className="flex justify-center gap-4 mt-2">
            {platformActiveUsers.map((entry) => (
              <div
                key={entry.name}
                className="flex items-center gap-1.5 text-xs text-text-secondary"
              >
                <div
                  className="w-2.5 h-2.5 rounded-full"
                  style={{ backgroundColor: entry.color }}
                />
                {entry.name}:{" "}
                <span className="font-semibold text-text">{entry.value}</span>
              </div>
            ))}
          </div>
        </div>

        {/* Platform Usage Intensity */}
        <div className="bg-card shadow-sm border border-border rounded-2xl p-6">
          <h3 className="text-base font-semibold text-text mb-4">
            {t("admin:dashboard.charts.platform_intensity_title", {
              defaultValue: "Requests API / usuario activo (30d)",
            })}
          </h3>
          <p className="text-xs text-text-tertiary mb-3">
            {t("admin:dashboard.charts.platform_intensity_hint", {
              defaultValue:
                "Promedio de requests HTTP autenticados (no clics de UI) entre usuarios activos en 30 días.",
            })}
          </p>
          <div className="h-56">
            {loading ? (
              <div className="h-full flex items-center justify-center">
                <RefreshCw className="h-8 w-8 animate-spin text-text-tertiary" />
              </div>
            ) : platformUsageIntensity.length > 0 ? (
              <ResponsiveContainer width="100%" height="100%" minWidth={1} minHeight={1}>
                <BarChart data={platformUsageIntensity}>
                  <CartesianGrid strokeDasharray="3 3" vertical={false} stroke="var(--color-border)" opacity={0.5} />
                  <XAxis
                    dataKey="name"
                    axisLine={false}
                    tickLine={false}
                    tick={{ fill: "var(--color-text-tertiary)", fontSize: 12 }}
                  />
                  <YAxis
                    axisLine={false}
                    tickLine={false}
                    tick={{ fill: "var(--color-text-tertiary)", fontSize: 12 }}
                  />
                  <Tooltip
                    contentStyle={{
                      borderRadius: "12px",
                      border: "none",
                      boxShadow: "0 10px 15px -3px rgba(0,0,0,0.1)",
                    }}
                  />
                  <Bar
                    dataKey="intensity"
                    fill="var(--color-primary)"
                    radius={[8, 8, 0, 0]}
                    barSize={48}
                    name={t("admin:dashboard.charts.platform_intensity_bar", {
                      defaultValue: "Requests / usuario activo",
                    })}
                  />
                </BarChart>
              </ResponsiveContainer>
            ) : (
              <div className="h-full flex items-center justify-center text-text-secondary text-sm">
                {t("admin:dashboard.charts.no_data")}
              </div>
            )}
          </div>
        </div>
      </div>

      {/* Top Usuarios por Actividad */}
      <div className="bg-card shadow-sm border border-border rounded-2xl p-6">
        <div className="flex items-center justify-between mb-5">
          <div className="flex items-center gap-2">
            <Activity className="h-5 w-5 text-primary" />
            <h3 className="text-lg font-semibold text-text">
              {t("admin:dashboard.top_users.title")}
            </h3>
          </div>
          <Link
            to="/admin/users"
            className="text-sm font-medium text-primary hover:text-primary-dark flex items-center gap-1 transition-colors"
          >
            {t("admin:dashboard.top_users.view_all")} <ArrowRight className="h-4 w-4" />
          </Link>
        </div>

        {loading ? (
          <div className="space-y-3">
            {[1, 2, 3].map((i) => (
              <div
                key={i}
                className="h-14 rounded-xl bg-surface-alt animate-pulse"
              />
            ))}
          </div>
        ) : topUsers.length === 0 ? (
          <div className="text-center py-10">
            <Users className="h-9 w-9 text-text-secondary opacity-25 mx-auto mb-3" />
            <p className="text-sm text-text-secondary">
              {t("admin:dashboard.top_users.no_users")}
            </p>
          </div>
        ) : (
          <div className="space-y-2">
            {topUsers.map((user, idx) => {
              const score =
                user.events_count + user.clients_count + user.products_count;
              const maxScore =
                topUsers[0].events_count +
                topUsers[0].clients_count +
                topUsers[0].products_count;
              const barPct =
                maxScore > 0 ? Math.round((score / maxScore) * 100) : 0;

              return (
                <div
                  key={user.id}
                  className="flex items-center gap-4 px-4 py-3 rounded-xl hover:bg-surface-alt transition-colors group"
                >
                  <span className="text-xs font-bold text-text-secondary w-5 text-center shrink-0">
                    {idx + 1}
                  </span>
                  <div className="h-9 w-9 rounded-xl bg-linear-to-br from-primary to-primary-dark flex items-center justify-center text-white font-bold text-sm shrink-0 shadow-sm">
                    {user.name.charAt(0).toUpperCase()}
                  </div>
                  <div className="flex-1 min-w-0">
                    <div className="flex items-center gap-2 mb-1">
                      <p className="text-sm font-semibold text-text truncate">
                        {user.name}
                      </p>
                      {getPlanBadge(user.plan)}
                    </div>
                    <div className="flex items-center gap-3">
                      <div className="flex-1 h-1.5 bg-surface-alt rounded-full overflow-hidden">
                        <div
                          className="h-full bg-primary rounded-full transition-all duration-500"
                          style={{ width: `${barPct}%` }}
                        />
                      </div>
                      <div className="flex items-center gap-3 text-xs text-text-secondary shrink-0">
                        <span title={t("admin:dashboard.top_users.events")}>
                          <Calendar className="h-3 w-3 inline mr-0.5" />
                          {user.events_count}
                        </span>
                        <span title={t("admin:dashboard.top_users.clients")}>
                          <Users className="h-3 w-3 inline mr-0.5" />
                          {user.clients_count}
                        </span>
                        <span
                          className="font-bold text-text"
                          title="Actividad total"
                        >
                          {t("admin:dashboard.top_users.total_points", { count: score })}
                        </span>
                      </div>
                    </div>
                  </div>
                </div>
              );
            })}
          </div>
        )}
      </div>

      {/* Resumen de Crecimiento */}
      <div className="bg-card shadow-sm border border-border rounded-2xl p-6">
        <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-4 mb-5">
          <h3 className="text-lg font-semibold text-text flex items-center gap-2">
            <TrendingUp className="h-5 w-5 text-success" aria-hidden="true" />
            {t("admin:dashboard.growth.title")}
          </h3>
          <Link
            to="/admin/users"
            className="text-sm font-medium text-primary hover:text-primary-dark flex items-center transition-colors"
          >
            {t("admin:dashboard.growth.view_all")} <ArrowRight className="h-4 w-4 ml-1" />
          </Link>
        </div>
        <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
          <div className="text-center p-6 bg-surface-alt rounded-2xl border border-border">
            <div className="text-3xl font-bold text-success">
              {loading ? "..." : (stats?.new_users_today ?? 0)}
            </div>
            <div className="text-sm text-text-secondary mt-2">{t("admin:dashboard.growth.new_today")}</div>
          </div>
          <div className="text-center p-6 bg-surface-alt rounded-2xl border border-border">
            <div className="text-3xl font-bold text-info">
              {loading ? "..." : (stats?.new_users_week ?? 0)}
            </div>
            <div className="text-sm text-text-secondary mt-2">
              {t("admin:dashboard.growth.last_7_days")}
            </div>
          </div>
          <div className="text-center p-6 bg-surface-alt rounded-2xl border border-border">
            <div className="text-3xl font-bold text-primary">
              {loading ? "..." : (stats?.new_users_month ?? 0)}
            </div>
            <div className="text-sm text-text-secondary mt-2">
              {t("admin:dashboard.growth.last_30_days")}
            </div>
          </div>
        </div>

        {/* Growth trend indicator */}
        {!loading && stats && (
          <div className="mt-4 pt-4 border-t border-border flex items-center gap-2">
            {stats.new_users_week >= stats.new_users_month / 4 ? (
              <>
                <TrendingUp className="h-4 w-4 text-success" />
                <p className="text-sm text-text-secondary">
                  {t("admin:dashboard.growth.healthy_msg", { 
                    week: stats.new_users_week, 
                    avg: Math.round(stats.new_users_month / 4) 
                  })}
                </p>
              </>
            ) : (
              <>
                <TrendingDown className="h-4 w-4 text-warning" />
                <p className="text-sm text-text-secondary">
                  {t("admin:dashboard.growth.below_avg_msg", { 
                    avg: Math.round(stats.new_users_month / 4) 
                  })}
                </p>
              </>
            )}
          </div>
        )}
      </div>

      {/* ── AUDIT LOG ── */}
      <AdminAuditLogSection />
    </div>
  );
};
