import { duration } from "../../core/formatters/figure.formatter.ts";
import { numberOf, pick } from "../../core/readers/json.reader.ts";
import { paint } from "./figure.view.ts";

const TICK_MS = 1000;
const MS_PER_SECOND = 1000;

export const STATS_EVENT = "relay-stats";

let latest: unknown = null;

export const repaint = function repaint(root: ParentNode): void {
    paint(root, latest);
};

const tickUptime = function tickUptime(): void {
    const startedAt = numberOf(pick(latest, "relay.startedAtMs"));
    const target = document.querySelector("[data-uptime]");
    if (startedAt === null || target === null || document.body.classList.contains("stale")) {
        return;
    }
    target.textContent = duration((Date.now() - startedAt) / MS_PER_SECOND);
};

const setStatus = function setStatus(state: "bad" | "good", text: string): void {
    const pill = document.getElementById("status");
    if (pill === null) {
        return;
    }
    pill.className = `pill pill--${state}`;
    pill.textContent = text;
};

export const received = function received(figures: unknown): void {
    latest = figures;
    document.body.classList.remove("loading", "stale");
    paint(document, latest);
    document.dispatchEvent(new CustomEvent(STATS_EVENT, { detail: figures }));
    tickUptime();
    setStatus("good", "Online");
};

export const stale = function stale(): void {
    document.body.classList.add("stale");
    setStatus("bad", "Unreachable");
};

export const tick = function tick(): void {
    window.setInterval(tickUptime, TICK_MS);
};
