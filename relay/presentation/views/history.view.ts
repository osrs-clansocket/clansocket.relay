import { type Series, seriesChart } from "../widgets/chart.widget.ts";
import { bytes, decimal, format, perSecond, percent, utcDay, whole } from "../../core/formatters/figure.formatter.ts";
import { cell, emptyRow, markCurrent } from "../builders/element.builder.ts";
import { incidentRow } from "../builders/incident.builder.ts";
import { field, listOf, numberOf } from "../../core/readers/json.reader.ts";
import { getJSON } from "../../runtime/adapters/http.adapter.ts";
import { hashParam } from "../../runtime/resolvers/tab.resolver.ts";

const RANGES: readonly string[] = ["24h", "7d", "30d", "90d"];
const DEFAULT_RANGE = "24h";
const STRIP_RANGE = "90d";
const RANGE_LABELS: Readonly<Record<string, string>> = {
    "24h": "24 hours",
    "30d": "30 days",
    "7d": "7 days",
    "90d": "90 days",
};
const INCIDENT_COLUMNS = 4;
const GOOD_UPTIME = 0.999;
const OK_UPTIME = 0.99;

const SERIES: readonly Series[] = [
    { format: (v) => `${decimal.format(v)} ms`, key: "latencyMs", title: "Probe latency", withPeak: true },
    { format: whole, key: "plugins", title: "Plugins online", withPeak: true },
    { format: whole, key: "streams", title: "Open streams", withPeak: true },
    { format: perSecond, key: "eventsIn", title: "Events in", withPeak: true },
    { format: perSecond, key: "eventsOut", title: "Events out", withPeak: true },
    { format: (v) => `${bytes(v)}/s`, key: "bytesIn", title: "Data in", withPeak: false },
];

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
    return format(numberOf(field(history, "uptime")), "ratio");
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
            const date = utcDay(numberOf(field(day, "startMs")) ?? 0);
            element.title = `${date}: ${uptime === null ? "no data" : percent.format(uptime)}`;
            return element;
        }),
    );
};

const renderIncidents = function renderIncidents(body: HTMLElement, list: readonly unknown[]): void {
    if (list.length === 0) {
        body.replaceChildren(emptyRow("No incidents recorded", INCIDENT_COLUMNS));
        return;
    }
    const nowMs = Date.now();
    body.replaceChildren(...list.map((incident) => incidentRow(incident, nowMs, true)));
};

const markRange = function markRange(nav: HTMLElement, range: string): void {
    markCurrent(
        nav.querySelectorAll<HTMLElement>("[data-range]"),
        (link) => link instanceof HTMLElement && link.dataset["range"] === range,
        "true",
    );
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

const shownWith = function shownWith(hosts: HistoryHosts, state: string): void {
    const { charts, incidents, ranges, strip, uptime } = hosts;
    hosts.state.textContent = state;
    hosts.state.hidden = state === "";
    for (const host of [charts, incidents, ranges, strip, uptime]) {
        host.hidden = state !== "";
    }
};

interface Loaded {
    readonly histories: ReadonlyMap<string, unknown>;
    readonly incidents: readonly unknown[];
}

const load = async function load(): Promise<Loaded> {
    const loaded = await Promise.all(RANGES.map(async (range) => getJSON(`/v1/history?range=${range}`)));
    const list = await getJSON("/v1/incidents");
    return {
        histories: new Map(RANGES.map((range, index) => [range, loaded[index]])),
        incidents: listOf(field(list, "incidents")),
    };
};

const draw = function draw(hosts: HistoryHosts, { histories, incidents }: Loaded, selected: string): void {
    renderUptime(hosts.uptime, histories);
    renderStrip(hosts.strip, listOf(field(histories.get(STRIP_RANGE), "days")));
    hosts.charts.replaceChildren(...SERIES.map((series) => seriesChart(histories.get(selected), series)));
    markRange(hosts.ranges, selected);
    renderIncidents(hosts.incidentRows, incidents);
    shownWith(hosts, "");
    hosts.strip.hidden = hosts.strip.childElementCount === 0;
};

let requests = 0;

export const mountHistory = async function mountHistory(root: HTMLElement): Promise<void> {
    const hosts = hostsOf(root);
    if (hosts === null) {
        return;
    }
    requests += 1;
    const own = requests;
    const selected = selectedRange();
    if (!hosts.state.hidden) {
        shownWith(hosts, "Loading the history.");
    }
    const loaded = await load().catch(() => null);
    if (own !== requests) {
        return;
    }
    if (loaded === null) {
        shownWith(hosts, "The history is unavailable right now. The live figures still update.");
        return;
    }
    draw(hosts, loaded, selected);
};
