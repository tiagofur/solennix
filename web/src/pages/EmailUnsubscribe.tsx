import React, { useMemo, useState } from "react";
import { Link, useSearchParams } from "react-router-dom";
import { useTranslation } from "react-i18next";
import { api } from "@/lib/api";
import { Logo } from "@/components/Logo";
import { CheckCircle2, AlertCircle, MailX } from "lucide-react";

type State = "idle" | "loading" | "done" | "error";

/**
 * One-click unsubscribe from lifecycle (onboarding / re-engagement) emails.
 * Requires an explicit click so email link scanners that pre-load the page
 * never unsubscribe the user by accident.
 */
export const EmailUnsubscribe: React.FC = () => {
  const { t } = useTranslation(["auth"]);
  const [searchParams] = useSearchParams();
  const [state, setState] = useState<State>("idle");

  const userId = useMemo(() => searchParams.get("u")?.trim() ?? "", [searchParams]);
  const token = useMemo(() => searchParams.get("t")?.trim() ?? "", [searchParams]);
  const validLink = userId !== "" && token !== "";

  const handleUnsubscribe = async () => {
    setState("loading");
    try {
      await api.post("/public/email/unsubscribe", { u: userId, t: token });
      setState("done");
    } catch {
      setState("error");
    }
  };

  const isError = !validLink || state === "error";

  return (
    <div className="min-h-screen bg-card flex items-center justify-center px-6 py-12">
      <div className="w-full max-w-lg bg-surface border border-border rounded-2xl shadow-sm p-8">
        <div className="flex justify-center mb-6">
          <Logo size={44} />
        </div>
        <div className="text-center space-y-4">
          <div className="flex justify-center">
            {state === "done" ? (
              <CheckCircle2 className="h-10 w-10 text-success" aria-hidden="true" />
            ) : isError ? (
              <AlertCircle className="h-10 w-10 text-error" aria-hidden="true" />
            ) : (
              <MailX className="h-10 w-10 text-primary" aria-hidden="true" />
            )}
          </div>
          <h1 className="text-2xl font-bold text-text">
            {state === "done"
              ? t("auth:email_unsubscribe.title_done")
              : isError
                ? t("auth:email_unsubscribe.title_error")
                : t("auth:email_unsubscribe.title")}
          </h1>
          <p className="text-text-secondary">
            {state === "done"
              ? t("auth:email_unsubscribe.description_done")
              : isError
                ? t("auth:email_unsubscribe.description_error")
                : t("auth:email_unsubscribe.description")}
          </p>
          {validLink && (state === "idle" || state === "loading") && (
            <button
              type="button"
              onClick={handleUnsubscribe}
              disabled={state === "loading"}
              className="inline-flex items-center justify-center rounded-xl bg-primary text-primary-foreground px-4 py-2.5 font-medium hover:opacity-90 transition-opacity disabled:opacity-60"
            >
              {t("auth:email_unsubscribe.confirm")}
            </button>
          )}
          <div>
            <Link to="/login" className="text-sm text-primary hover:underline">
              {t("auth:email_unsubscribe.go_to_app")}
            </Link>
          </div>
        </div>
      </div>
    </div>
  );
};
