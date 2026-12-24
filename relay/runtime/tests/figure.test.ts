import { describe, expect, test } from "bun:test";

process.env["TZ"] = "America/Los_Angeles";

const { utcDay } = await import("../../core/formatters/figure.formatter.ts");

const DAY_START = Date.parse("2026-12-24T00:00:00Z");
const UTC_DAY = 24;
const LOCAL_DAY = 23;

describe("utcDay", () => {
    test("names the UTC day for a reader west of UTC", () => {
        expect(new Date(DAY_START).getDate()).toBe(LOCAL_DAY);
        const text = utcDay(DAY_START);
        expect(text).toContain(String(UTC_DAY));
        expect(text).not.toContain(String(LOCAL_DAY));
        expect(text.endsWith(" UTC")).toBe(true);
    });
});
