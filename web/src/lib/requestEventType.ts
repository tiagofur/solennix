import type { TFunction } from "i18next";

/** Event type keys the public request form sends (see RequestForm.tsx). */
const EVENT_TYPE_KEYS: readonly string[] = [
  "wedding",
  "birthday",
  "xv_years",
  "corporate",
  "graduation",
  "other",
];

/**
 * Translated label for a request's event type. Older requests and API clients
 * can hold free text, which is returned unchanged.
 */
export function requestEventTypeLabel(eventType: string, t: TFunction): string {
  return EVENT_TYPE_KEYS.includes(eventType)
    ? t(`requests:event_types.${eventType}`)
    : eventType;
}
