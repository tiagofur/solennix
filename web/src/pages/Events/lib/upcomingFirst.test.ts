import { describe, it, expect } from "vitest";
import { upcomingFirst } from "./upcomingFirst";

const sortIds = (events: { id: string; event_date: string; start_time?: string | null }[]) =>
  [...events].sort(upcomingFirst("2026-12-22")).map((e) => e.id);

describe("upcomingFirst", () => {
  it("lists today and future soonest first, then past most recent first", () => {
    expect(
      sortIds([
        { id: "last-month", event_date: "2026-11-22" },
        { id: "next-year", event_date: "2027-01-05" },
        { id: "yesterday", event_date: "2026-12-21" },
        { id: "tomorrow", event_date: "2026-12-23" },
        { id: "today", event_date: "2026-12-22" },
      ]),
    ).toEqual(["today", "tomorrow", "next-year", "yesterday", "last-month"]);
  });

  it("orders a day by start time with untimed events last, also in the past", () => {
    expect(
      sortIds([
        { id: "past-untimed", event_date: "2026-12-01", start_time: null },
        { id: "past-noon", event_date: "2026-12-01", start_time: "12:00:00" },
        { id: "untimed", event_date: "2026-12-22", start_time: null },
        { id: "evening", event_date: "2026-12-22", start_time: "19:00:00" },
        { id: "morning", event_date: "2026-12-22", start_time: "09:00:00" },
      ]),
    ).toEqual(["morning", "evening", "untimed", "past-noon", "past-untimed"]);
  });
});
