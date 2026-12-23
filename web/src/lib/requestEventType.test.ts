import { describe, expect, it } from "vitest";
import i18n from "i18next";
import en from "@/i18n/locales/en/requests.json";
import es from "@/i18n/locales/es/requests.json";
import { requestEventTypeLabel } from "./requestEventType";

const LABELS = {
  es: {
    wedding: "Boda",
    birthday: "Cumpleaños",
    xv_years: "XV Años",
    corporate: "Corporativo",
    graduation: "Graduación",
    other: "Otro",
  },
  en: {
    wedding: "Wedding",
    birthday: "Birthday",
    xv_years: "Quinceañera / XV",
    corporate: "Corporate",
    graduation: "Graduation",
    other: "Other",
  },
};

describe("requestEventTypeLabel", () => {
  describe.each(["es", "en"] as const)("in %s", (lng) => {
    const instance = i18n.createInstance();
    void instance.init({
      lng,
      initAsync: false,
      resources: { es: { requests: es }, en: { requests: en } },
    });

    it.each(Object.entries(LABELS[lng]))("translates %s", (key, label) => {
      expect(requestEventTypeLabel(key, instance.t)).toBe(label);
    });

    it.each(["boda", "Boda: jardín", "a.b", "constructor"])(
      "returns free text %s unchanged",
      (text) => {
        expect(requestEventTypeLabel(text, instance.t)).toBe(text);
      },
    );
  });
});
