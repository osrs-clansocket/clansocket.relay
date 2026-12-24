import { type Series, seriesChart } from "../widgets/chart.widget.ts";
import { isRestart } from "../../core/rules/incident.rule.ts";
import { emptyRow, setAll } from "../builders/element.builder.ts";
import { incidentRow } from "../builders/incident.builder.ts";
import { format, number, perSecond, whole } from "../../core/formatters/figure.formatter.ts";
import { field, listOf, numberOf } from "../../core/readers/json.reader.ts";
import { getJSON } from "../../runtime/adapters/http.adapter.ts";

const RECENT = 3;
const RECENT_COLUMNS = 3;
const TRENDS: readonly Series[] = [
    { format: whole, key: "plugins", title: "Plugins online, 24 hours", withPeak: true },
    { format: perSecond, key: "eventsIn", title: "Events in, 24 hours", withPeak: true },
];

const renderTrends = function renderTrends(host: HTMLElement, history: unknown): void {
    host.replaceChildren(...TRENDS.map((series) => seriesChart(history, series)));
    host.hidden = false;
};

const renderRecent = function renderRecent(card: HTMLElement, list: readonly unknown[]): void {
    const body = card.querySelector("tbody");
    if (body === null) {
        return;
    }
    const recent = list.slice(0, RECENT);
    if (recent.length === 0) {
        body.replaceChildren(emptyRow("No incidents recorded", RECENT_COLUMNS));
    } else {
        const nowMs = Date.now();
        body.replaceChildren(...recent.map((incident) => incidentRow(incident, nowMs, false)));
    }
    card.hidden = false;
};

const loadHistory = async function loadHistory(root: HTMLElement): Promise<void> {
    try {
        const [history, incidents] = await Promise.all([getJSON("/v1/history?range=24h"), getJSON("/v1/incidents")]);
        const uptimeText = format(numberOf(field(history, "uptime")), "ratio");
        const list = listOf(field(incidents, "incidents"));
        setAll(root, "[data-home-uptime]", uptimeText);
        setAll(root, "[data-home-uptime-short]", uptimeText);
        setAll(root, "[data-home-incidents]", number.format(list.filter((incident) => !isRestart(incident)).length));
        const trends = root.querySelector<HTMLElement>("[data-home-trends]");
        if (trends !== null) {
            renderTrends(trends, history);
        }
        const recent = root.querySelector<HTMLElement>("[data-home-recent]");
        if (recent !== null) {
            renderRecent(recent, list);
        }
    } catch {
        setAll(root, "[data-home-uptime]", "History unavailable");
        setAll(root, "[data-home-uptime-short]", "-");
        setAll(root, "[data-home-incidents]", "-");
    }
};

const loadConsumers = async function loadConsumers(root: HTMLElement): Promise<void> {
    try {
        const directory = await getJSON("/assets/consumer.asset.json");
        setAll(root, "[data-home-consumers]", number.format(listOf(field(directory, "consumers")).length));
    } catch {
        setAll(root, "[data-home-consumers]", "-");
    }
};

export const mountOverview = async function mountOverview(root: HTMLElement): Promise<void> {
    await Promise.all([loadHistory(root), loadConsumers(root)]);
};
