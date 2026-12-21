import React, { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link } from "react-router-dom";
import { useTranslation } from "react-i18next";
import { Check, ExternalLink, Loader2, X } from "lucide-react";
import {
  unlockRequestService,
  type AdminUnlockRequest,
  type UnlockRequestStatus,
} from "@/services/unlockRequestService";
import { ApiHttpError } from "@/lib/api";
import { useToast } from "@/hooks/useToast";
import { queryKeys } from "@/hooks/queries/queryKeys";

const FILTERS: UnlockRequestStatus[] = ["pending_review", "approved", "rejected"];
const NOTES_MAX = 2000;

type Decision = { request: AdminUnlockRequest; approve: boolean };

/**
 * Admin queue for blocked-account unlock requests (#367). Approving
 * reactivates the account; both decisions email the user.
 */
export const AdminUnlockRequests: React.FC = () => {
  const { t, i18n } = useTranslation(["admin", "common"]);
  const qc = useQueryClient();
  const addToast = useToast((s) => s.addToast);
  const [status, setStatus] = useState<UnlockRequestStatus>("pending_review");
  const [decision, setDecision] = useState<Decision | null>(null);
  const [notes, setNotes] = useState("");

  const { data = [], isLoading, isError } = useQuery({
    queryKey: queryKeys.admin.unlockRequests(status),
    queryFn: () => unlockRequestService.list(status),
  });

  const review = useMutation({
    mutationFn: ({ request, approve }: Decision) => {
      const trimmed = notes.trim() || undefined;
      return approve
        ? unlockRequestService.approve(request.id, trimmed)
        : unlockRequestService.reject(request.id, trimmed);
    },
    onSuccess: (_res, { approve }) => {
      addToast(t(approve ? "admin:unlock_requests.approved_toast" : "admin:unlock_requests.rejected_toast"), "success");
    },
    onError: (err) => {
      const conflict = err instanceof ApiHttpError && err.statusCode === 409;
      addToast(t(conflict ? "admin:unlock_requests.already_reviewed" : "admin:unlock_requests.error"), "error");
    },
    onSettled: () => {
      setDecision(null);
      setNotes("");
      qc.invalidateQueries({ queryKey: ["admin", "unlock-requests"] });
      qc.invalidateQueries({ queryKey: queryKeys.admin.users });
    },
  });

  const formatDate = (value?: string) =>
    value ? new Date(value).toLocaleString(i18n.language, { dateStyle: "medium", timeStyle: "short" }) : "";

  return (
    <div className="mx-auto max-w-5xl px-4 py-8" data-testid="admin-unlock-requests">
      <div className="mb-6">
        <h1 className="text-2xl font-black tracking-tight text-text">{t("admin:unlock_requests.title")}</h1>
        <p className="mt-1 text-sm text-text-secondary">{t("admin:unlock_requests.subtitle")}</p>
      </div>

      <div className="mb-5 flex flex-wrap gap-2" role="tablist">
        {FILTERS.map((f) => (
          <button
            key={f}
            type="button"
            role="tab"
            aria-selected={status === f}
            onClick={() => setStatus(f)}
            className={`rounded-full px-4 py-1.5 text-sm font-medium transition-colors ${
              status === f
                ? "bg-primary text-white"
                : "border border-border bg-card text-text-secondary hover:bg-surface-alt"
            }`}
          >
            {t(`admin:unlock_requests.filter.${f}`)}
          </button>
        ))}
      </div>

      {isLoading && (
        <div className="flex justify-center py-16">
          <Loader2 className="h-8 w-8 animate-spin text-primary" />
        </div>
      )}
      {isError && <p className="text-sm text-error">{t("admin:unlock_requests.load_error")}</p>}

      {!isLoading && !isError && data.length === 0 && (
        <p className="rounded-2xl border border-border bg-card px-4 py-10 text-center text-sm text-text-secondary">
          {t("admin:unlock_requests.empty")}
        </p>
      )}

      <ul className="space-y-4">
        {data.map((item) => (
          <li key={item.id} className="rounded-2xl border border-border bg-card p-4" data-testid={`unlock-request-${item.id}`}>
            <div className="flex flex-col gap-4 sm:flex-row sm:items-start">
              <div className="min-w-0 flex-1 space-y-3">
                <div className="flex flex-wrap items-center gap-2">
                  <h3 className="text-base font-bold text-text">{item.user_name || item.user_email}</h3>
                  <span className="rounded-full bg-surface-alt px-2 py-0.5 text-xs text-text-secondary">
                    {t(`admin:unlock_requests.status.${item.status}`)}
                  </span>
                  <Link
                    to={`/admin/users/${item.user_id}`}
                    className="inline-flex items-center gap-1 text-xs font-semibold text-primary hover:underline"
                  >
                    {t("admin:unlock_requests.view_user")}
                    <ExternalLink className="h-3 w-3" />
                  </Link>
                </div>
                <p className="text-sm text-text-secondary">
                  {item.user_email} · {t("admin:unlock_requests.requested_at", { date: formatDate(item.created_at) })}
                  {item.blocked_at && <> · {t("admin:unlock_requests.blocked_at", { date: formatDate(item.blocked_at) })}</>}
                </p>

                <div>
                  <p className="text-xs font-semibold uppercase tracking-wide text-text-tertiary">
                    {t("admin:unlock_requests.user_reason")}
                  </p>
                  <p className="mt-1 whitespace-pre-wrap break-words text-sm text-text">{item.reason}</p>
                </div>

                {/* Approving clears the block data, so reviewed requests may have none. */}
                {(item.status === "pending_review" || item.blocked_reason) && (
                <div className="rounded-xl bg-surface-alt px-3 py-2">
                  <p className="text-xs font-semibold uppercase tracking-wide text-text-tertiary">
                    {t("admin:unlock_requests.internal_reason")}
                  </p>
                  <p className="mt-0.5 text-sm text-text">
                    {item.blocked_reason || t("admin:unlock_requests.no_internal_reason")}
                  </p>
                </div>
                )}

                {item.reviewed_at && (
                  <p className="text-xs text-text-secondary">
                    {t("admin:unlock_requests.reviewed_at", { date: formatDate(item.reviewed_at) })}
                    {item.review_notes && <> · {t("admin:unlock_requests.review_notes")}: {item.review_notes}</>}
                  </p>
                )}
              </div>

              {item.status === "pending_review" && (
                <div className="flex shrink-0 flex-row gap-2 sm:flex-col">
                  <button
                    type="button"
                    disabled={review.isPending}
                    onClick={() => setDecision({ request: item, approve: true })}
                    className="inline-flex items-center justify-center gap-1 rounded-xl bg-success px-3 py-2 text-xs font-bold text-white disabled:opacity-50"
                    data-testid={`approve-${item.id}`}
                  >
                    <Check className="h-3.5 w-3.5" />
                    {t("admin:unlock_requests.approve")}
                  </button>
                  <button
                    type="button"
                    disabled={review.isPending}
                    onClick={() => setDecision({ request: item, approve: false })}
                    className="inline-flex items-center justify-center gap-1 rounded-xl border border-error/40 px-3 py-2 text-xs font-bold text-error disabled:opacity-50"
                    data-testid={`reject-${item.id}`}
                  >
                    <X className="h-3.5 w-3.5" />
                    {t("admin:unlock_requests.reject")}
                  </button>
                </div>
              )}
            </div>
          </li>
        ))}
      </ul>

      {decision && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/40 p-4">
          <div
            role="dialog"
            aria-modal="true"
            aria-labelledby="unlock-decision-title"
            className="w-full max-w-md rounded-2xl border border-border bg-card p-5 shadow-xl"
          >
            <h2 id="unlock-decision-title" className="text-base font-bold text-text">
              {t(decision.approve ? "admin:unlock_requests.confirm_approve_title" : "admin:unlock_requests.confirm_reject_title")}
            </h2>
            <p className="mt-1 text-sm text-text-secondary">
              {t(decision.approve ? "admin:unlock_requests.confirm_approve_body" : "admin:unlock_requests.confirm_reject_body", {
                email: decision.request.user_email,
              })}
            </p>
            <label htmlFor="unlock-notes" className="mt-4 block text-xs font-semibold text-text-secondary">
              {t("admin:unlock_requests.notes_label")}
            </label>
            <textarea
              id="unlock-notes"
              value={notes}
              onChange={(e) => setNotes(e.target.value)}
              rows={3}
              maxLength={NOTES_MAX}
              className="mt-1 w-full rounded-xl border border-border bg-surface px-3 py-2 text-sm text-text"
              data-testid="unlock-notes"
            />
            <div className="mt-4 flex justify-end gap-2">
              <button
                type="button"
                onClick={() => {
                  setDecision(null);
                  setNotes("");
                }}
                className="rounded-xl border border-border px-3 py-2 text-sm font-medium"
              >
                {t("common:actions.cancel", { defaultValue: "Cancel" })}
              </button>
              <button
                type="button"
                disabled={review.isPending}
                onClick={() => review.mutate(decision)}
                className={`rounded-xl px-3 py-2 text-sm font-bold text-white disabled:opacity-50 ${
                  decision.approve ? "bg-success" : "bg-error"
                }`}
                data-testid="unlock-confirm"
              >
                {t(decision.approve ? "admin:unlock_requests.approve" : "admin:unlock_requests.reject")}
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
};
