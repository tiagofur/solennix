type DatedEvent = { id: string; event_date: string; start_time?: string | null };

/**
 * Comparator for "Upcoming first": today's and future events soonest first,
 * then past ones most recent first. Within a day, by start time with untimed
 * events last. `today` is the user's local day (yyyy-MM-dd).
 *
 * Mirrors the backend's `sort=upcoming`, which orders the unfiltered list.
 */
export const upcomingFirst =
  (today: string) =>
  (a: DatedEvent, b: DatedEvent): number => {
    const aDay = a.event_date.slice(0, 10);
    const bDay = b.event_date.slice(0, 10);
    const aIsPast = aDay < today;
    if (aIsPast !== bDay < today) return aIsPast ? 1 : -1;
    if (aDay !== bDay) return aDay < bDay === aIsPast ? 1 : -1;
    // "~" sorts after any digit, so untimed events go last.
    const aTime = a.start_time || "~";
    const bTime = b.start_time || "~";
    if (aTime !== bTime) return aTime < bTime ? -1 : 1;
    return a.id < b.id ? -1 : 1;
  };
