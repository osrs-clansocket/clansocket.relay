import { cell, emptyRow, setAll } from "./dom.ts";
import { dateTime, label, number, percent, perSecond, whole } from "./format.ts";
import { type Series, incidentLength, isRestart, seriesChart } from "./history.ts";
import { field, getJSON, listOf, numberOf, stringOf } from "./json.ts";

const RECENT = 3;
const TRENDS: readonly Series[] = [
    { title: "Plugins online, 24 hours", key: "plugins", withPeak: true, format: whole },
    { title: "Events in, 24 hours", key: "eventsIn", withPeak: true, format: perSecond },
];

function renderTrends(host: HTMLElement, history: unknown): void {
    host.replaceChildren(...TRENDS.map((series) => seriesChart(history, series)));
    host.hidden = false;
}

function renderRecent(card: HTMLElement, list: readonly unknown[]): void {
    const body = card.querySelector("tbody");
    if (body === null) {
        return;
    }
    const recent = list.slice(0, RECENT);
    if (recent.length === 0) {
        body.replaceChildren(emptyRow("No incidents recorded", 3));
    } else {
        body.replaceChildren(
            ...recent.map((incident) => {
                const row = document.createElement("tr");
                row.append(
                    cell("td", dateTime.format(new Date(numberOf(field(incident, "startMs")) ?? 0))),
                    cell("td", incidentLength(incident), "num"),
                    cell("td", label(stringOf(field(incident, "cause")))),
                );
                return row;
            }),
        );
    }
    card.hidden = false;
}

async function loadHistory(root: HTMLElement): Promise<void> {
    try {
        const [history, incidents] = await Promise.all([getJSON("/v1/history?range=24h"), getJSON("/v1/incidents")]);
        const uptime = numberOf(field(history, "uptime"));
        const uptimeText = uptime === null ? "-" : percent.format(uptime);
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
}

async function loadConsumers(root: HTMLElement): Promise<void> {
    try {
        const directory = await getJSON("/assets/consumers.json");
        setAll(root, "[data-home-consumers]", number.format(listOf(field(directory, "consumers")).length));
    } catch {
        setAll(root, "[data-home-consumers]", "-");
    }
}

export async function mountOverview(root: HTMLElement): Promise<void> {
    await Promise.all([loadHistory(root), loadConsumers(root)]);
}
