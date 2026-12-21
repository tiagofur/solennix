import React, { useId, useState } from "react";
import { useTranslation } from "react-i18next";
import { AlertCircle, CheckCircle, Lock, Send } from "lucide-react";
import { api, ApiHttpError } from "../lib/api";

export const UNLOCK_REASON_MIN = 20;
export const UNLOCK_REASON_MAX = 2000;

type Props = {
  /** unlock_request_token from the blocked sign-in response. */
  token: string;
};

type Outcome =
  | { kind: "sent" }
  | { kind: "already_pending" }
  | { kind: "not_blocked" }
  | { kind: "expired" };

/**
 * Shown on the login screen when the account is blocked (#367): a neutral
 * notice plus a form to ask for a review. Never shows the internal reason.
 */
export const UnlockRequestPanel: React.FC<Props> = ({ token }) => {
  const { t } = useTranslation(["auth"]);
  const reasonId = useId();
  const [open, setOpen] = useState(false);
  const [reason, setReason] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [outcome, setOutcome] = useState<Outcome | null>(null);

  const length = reason.trim().length;
  const valid = length >= UNLOCK_REASON_MIN && length <= UNLOCK_REASON_MAX;

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!valid || submitting) return;
    setSubmitting(true);
    setError(null);
    try {
      await api.post("/auth/unlock-request", { token, reason: reason.trim() });
      setOutcome({ kind: "sent" });
    } catch (err) {
      const code = err instanceof ApiHttpError ? err.code : undefined;
      if (code === "already_pending") setOutcome({ kind: "already_pending" });
      else if (code === "account_not_blocked") setOutcome({ kind: "not_blocked" });
      else if (code === "invalid_token") setOutcome({ kind: "expired" });
      else if (code === "invalid_reason") setError(t("auth:unlock_request.reason_hint", { min: UNLOCK_REASON_MIN, max: UNLOCK_REASON_MAX }));
      else setError((err as Error)?.message || t("auth:unlock_request.error"));
    } finally {
      setSubmitting(false);
    }
  };

  if (outcome) {
    const success = outcome.kind === "sent" || outcome.kind === "already_pending";
    return (
      <div
        className={`flex items-start gap-3 rounded-xl border p-4 mb-6 ${
          success ? "bg-success/5 border-success/30 text-success" : "bg-warning/5 border-warning/30 text-text"
        }`}
        role="status"
        data-testid="unlock-request-outcome"
      >
        {success ? <CheckCircle className="h-5 w-5 shrink-0 mt-0.5" /> : <AlertCircle className="h-5 w-5 shrink-0 mt-0.5 text-warning" />}
        <p className="text-sm">{t(`auth:unlock_request.outcome.${outcome.kind}`)}</p>
      </div>
    );
  }

  return (
    <div className="rounded-xl border border-error/30 bg-error/5 p-4 mb-6" data-testid="unlock-request-panel">
      <div className="flex items-start gap-3" role="alert">
        <Lock className="h-5 w-5 shrink-0 mt-0.5 text-error" />
        <div className="text-sm text-text space-y-1">
          <p className="font-semibold text-error">{t("auth:unlock_request.blocked_title")}</p>
          <p className="text-text-secondary">{t("auth:unlock_request.blocked_body")}</p>
        </div>
      </div>

      {!open ? (
        <button
          type="button"
          onClick={() => setOpen(true)}
          className="mt-4 w-full rounded-xl border border-border bg-card py-2.5 text-sm font-semibold text-text hover:border-primary/40 hover:bg-surface-alt transition-colors"
        >
          {t("auth:unlock_request.open_form")}
        </button>
      ) : (
        <form onSubmit={submit} className="mt-4 space-y-3" noValidate>
          <label htmlFor={reasonId} className="block text-sm font-semibold text-text-secondary">
            {t("auth:unlock_request.reason_label")}
          </label>
          <textarea
            id={reasonId}
            value={reason}
            onChange={(e) => setReason(e.target.value)}
            rows={5}
            maxLength={UNLOCK_REASON_MAX}
            placeholder={t("auth:unlock_request.reason_placeholder")}
            aria-describedby={`${reasonId}-hint`}
            className="w-full rounded-xl border border-border bg-card px-3 py-2.5 text-sm text-text placeholder-text-tertiary focus:outline-none focus:ring-2 focus:ring-primary/40 focus:border-primary"
          />
          <div id={`${reasonId}-hint`} className="flex justify-between gap-3 text-xs text-text-tertiary">
            <span>{t("auth:unlock_request.reason_hint", { min: UNLOCK_REASON_MIN, max: UNLOCK_REASON_MAX })}</span>
            <span aria-live="polite">{length}/{UNLOCK_REASON_MAX}</span>
          </div>
          {error && (
            <p className="flex items-center gap-1 text-xs text-error" role="alert">
              <AlertCircle className="h-3.5 w-3.5" /> {error}
            </p>
          )}
          <p className="text-xs text-text-tertiary">{t("auth:unlock_request.sla")}</p>
          <button
            type="submit"
            disabled={!valid || submitting}
            className="w-full premium-gradient text-white py-3 rounded-xl font-bold text-sm flex items-center justify-center gap-2 disabled:opacity-60 disabled:cursor-not-allowed"
          >
            <Send className="h-4 w-4" />
            {submitting ? t("auth:unlock_request.submitting") : t("auth:unlock_request.submit")}
          </button>
        </form>
      )}
    </div>
  );
};
