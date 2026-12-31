import i18n from "./config";

export type AccountLanguage = "es" | "en";

/**
 * Language to store on a new account: the one the interface shows now.
 * Accounts support `es` and `en`; anything else falls back to Spanish, like the UI.
 */
export const getAccountLanguage = (): AccountLanguage =>
  i18n.resolvedLanguage === "en" ? "en" : "es";
