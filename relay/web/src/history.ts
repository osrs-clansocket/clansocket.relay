import { type ChartSpec, type Point, lineChart } from "./chart.ts";
import { bytes, dateTime, decimal, duration, label, perSecond, percent, whole } from "./format.ts";
import { cell, emptyRow } from "./dom.ts";
import { field, getJSON, listOf, numberOf, stringOf } from "./json.ts";
import { hashParam } from "./tabs.ts";

const RANGES: readonly string[] = ["24h", "7d", "30d", "90d"];
const DEFAULT_RANGE = "24h";
const STRIP_RANGE = "90d";
const RANGE_LABELS: Readonly<Record<string, string>> = {
    "24h": "24 hours",
    "30d": "30 days",
    "7d": "7 days",
    "90d": "90 days",
};
const GOOD_UPTIME = 0.999;
const OK_UPTIME = 0.99;
const MS_PER_SECOND = 1000;
const RESTART = "restart";

export interface Series {
    readonly title: string;
    readonly key: string;
    readonly withPeak: boolean;
    readonly format: (value: number) => string;
}

const SERIES: readonly Series[] = [
    { format: (v) => `${decimal.format(v)} ms`, key: "latencyMs", title: "Probe latency", withPeak: true },
    { format: whole, key: "plugins", title: "Plugins online", withPeak: true },
    { format: whole, key: "streams", title: "Open streams", withPeak: true },
    { format: perSecond, key: "eventsIn", title: "Events in", withPeak: true },
    { format: perSecond, key: "eventsOut", title: "Events out", withPeak: true },
    { format: (v) => `${bytes(v)}/s`, key: "bytesIn", title: "Data in", withPeak: false },
];

const seriesPoints = function seriesPoints(history: unknown, key: string): Point[] {
    return listOf(field(history, "samples")).map((sample) => ({
        t: numberOf(field(sample, "t")) ?? 0,
        v: (numberOf(field(sample, "nUp")) ?? 0) > 0 ? numberOf(field(sample, key)) : null,
    }));
};

export const seriesChart = function seriesChart(history: unknown, series: Series): HTMLElement {
    const spec: ChartSpec = {
        format: series.format,
        from: numberOf(field(history, "fromMs")) ?? 0,
        peak: series.withPeak ? numberOf(field(field(history, "peaks"), series.key)) : null,
        points: seriesPoints(history, series.key),
        title: series.title,
        to: numberOf(field(history, "toMs")) ?? 0,
    };
    return lineChart(spec);
};

export const isRestart = function isRestart(incident: unknown): boolean {
    return stringOf(field(incident, "cause")) === RESTART;
};

export const incidentLength = function incidentLength(incident: unknown): string {
    if (isRestart(incident)) {
        return "-";
    }
    const start = numberOf(field(incident, "startMs")) ?? 0;
    const end = numberOf(field(incident, "endMs")) ?? Date.now();
    return duration((end - start) / MS_PER_SECOND);
};

const dayClass = function dayClass(uptime: number | null): string {
    if (uptime === null) {
        return "";
    }
    if (uptime >= GOOD_UPTIME) {
        return "strip__day--good";
    }
    if (uptime >= OK_UPTIME) {
        return "strip__day--ok";
    }
    return "strip__day--bad";
};

const uptimeText = function uptimeText(history: unknown): string {
    const uptime = numberOf(field(history, "uptime"));
    return uptime === null ? "-" : percent.format(uptime);
};

const renderUptime = function renderUptime(host: HTMLElement, histories: ReadonlyMap<string, unknown>): void {
    host.replaceChildren(
        ...RANGES.map((range) => {
            const card = document.createElement("div");
            card.className = "card";
            card.append(
                cell("span", `Uptime, ${RANGE_LABELS[range] ?? range}`, "card__label"),
                cell("span", uptimeText(histories.get(range)), "card__value"),
            );
            return card;
        }),
    );
};

const renderStrip = function renderStrip(host: HTMLElement, days: readonly unknown[]): void {
    host.replaceChildren(
        ...days.map((day) => {
            const uptime = numberOf(field(day, "uptime"));
            const element = document.createElement("span");
            element.className = `strip__day ${dayClass(uptime)}`;
            const date = new Date(numberOf(field(day, "startMs")) ?? 0).toLocaleDateString();
            element.title = `${date}: ${uptime === null ? "no data" : percent.format(uptime)}`;
            return element;
        }),
    );
};

const renderIncidents = function renderIncidents(body: HTMLElement, list: readonly unknown[]): void {
    if (list.length === 0) {
        body.replaceChildren(emptyRow("No incidents recorded", 4));
        return;
    }
    body.replaceChildren(
        ...list.map((incident) => {
            const row = document.createElement("tr");
            const end = numberOf(field(incident, "endMs"));
            row.append(
                cell("td", dateTime.format(new Date(numberOf(field(incident, "startMs")) ?? 0))),
                cell("td", end === null ? "Ongoing" : dateTime.format(new Date(end))),
                cell("td", incidentLength(incident), "num"),
                cell("td", label(stringOf(field(incident, "cause")))),
            );
            return row;
        }),
    );
};

const markRange = function markRange(nav: HTMLElement, range: string): void {
    for (const link of nav.querySelectorAll<HTMLElement>("[data-range]")) {
        if (link.dataset["range"] === range) {
            link.setAttribute("aria-current", "true");
        } else {
            link.removeAttribute("aria-current");
        }
    }
};

const selectedRange = function selectedRange(): string {
    const asked = hashParam("range");
    return asked !== null && RANGES.includes(asked) ? asked : DEFAULT_RANGE;
};

interface HistoryHosts {
    readonly state: HTMLElement;
    readonly uptime: HTMLElement;
    readonly strip: HTMLElement;
    readonly incidents: HTMLElement;
    readonly incidentRows: HTMLElement;
    readonly ranges: HTMLElement;
    readonly charts: HTMLElement;
}

const hostsOf = function hostsOf(root: HTMLElement): HistoryHosts | null {
    const state = root.querySelector<HTMLElement>("[data-history-state]");
    const uptime = root.querySelector<HTMLElement>("[data-history-uptime]");
    const strip = root.querySelector<HTMLElement>("[data-history-strip]");
    const incidents = root.querySelector<HTMLElement>("[data-history-incidents]");
    const incidentRows = incidents?.querySelector<HTMLElement>("tbody") ?? null;
    const ranges = root.querySelector<HTMLElement>("[data-history-ranges]");
    const charts = root.querySelector<HTMLElement>("[data-history-charts]");
    if (
        state === null ||
        uptime === null ||
        strip === null ||
        incidents === null ||
        incidentRows === null ||
        ranges === null ||
        charts === null
    ) {
        return null;
    }
    return { charts, incidentRows, incidents, ranges, state, strip, uptime };
};

export const mountHistory = async function mountHistory(root: HTMLElement): Promise<void> {
    const hosts = hostsOf(root);
    if (hosts === null) {
        return;
    }
    const selected = selectedRange();
    try {
        const loaded = await Promise.all(RANGES.map(async (range) => getJSON(`/v1/history?range=${range}`)));
        const histories = new Map(RANGES.map((range, index) => [range, loaded[index]]));
        const list = await getJSON("/v1/incidents");
        renderUptime(hosts.uptime, histories);
        renderStrip(hosts.strip, listOf(field(histories.get(STRIP_RANGE), "days")));
        hosts.charts.replaceChildren(...SERIES.map((series) => seriesChart(histories.get(selected), series)));
        markRange(hosts.ranges, selected);
        renderIncidents(hosts.incidentRows, listOf(field(list, "incidents")));
        hosts.state.hidden = true;
        hosts.uptime.hidden = false;
        hosts.strip.hidden = hosts.strip.childElementCount === 0;
        hosts.ranges.hidden = false;
        hosts.charts.hidden = false;
        hosts.incidents.hidden = false;
    } catch {
        hosts.state.textContent = "The history is unavailable right now. The live figures still update.";
    }
};
