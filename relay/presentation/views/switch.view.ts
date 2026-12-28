import { button, emptyRow } from "../builders/element.builder.ts";

const ALL = "All";
const STREAM_COLUMNS = 4;
const EVENT_LINK = "/assets/protocol.generated.html#event-";

interface FilterHosts {
    readonly body: HTMLElement;
    readonly input: HTMLInputElement;
    readonly chips: HTMLElement;
    readonly count: HTMLElement | null;
}

const filterHostsOf = function filterHostsOf(root: HTMLElement): FilterHosts | null {
    const body = root.querySelector<HTMLElement>('[data-streams="switches"]');
    const input = root.querySelector<HTMLInputElement>("[data-streams-filter]");
    const chips = root.querySelector<HTMLElement>("[data-streams-groups]");
    const count = root.querySelector<HTMLElement>("[data-streams-count]");
    if (body === null || input === null || chips === null) {
        return null;
    }
    return { body, chips, count, input };
};

const openEventsHere = function openEventsHere(root: HTMLElement): void {
    for (const link of root.querySelectorAll<HTMLAnchorElement>(`a[href^="${EVENT_LINK}"]`)) {
        const event = link.getAttribute("href")?.slice(EVENT_LINK.length) ?? "";
        link.setAttribute("href", `#api?event=${encodeURIComponent(event)}`);
    }
};

const matches = function matches(row: HTMLElement, text: string, group: string): boolean {
    if (group !== ALL && row.dataset["group"] !== group) {
        return false;
    }
    return (row.textContent ?? "").toLowerCase().includes(text.trim().toLowerCase());
};

const chipOf = function chipOf(name: string, onPick: () => void): HTMLButtonElement {
    const chip = button(name, "filter__chip");
    chip.dataset["group"] = name;
    chip.addEventListener("click", onPick);
    return chip;
};

interface Table {
    readonly rows: readonly HTMLElement[];
    readonly none: HTMLElement;
}

const showMatches = function showMatches({ chips, count, input }: FilterHosts, table: Table, group: string): void {
    const hits = table.rows.filter((row) => matches(row, input.value, group));
    for (const row of table.rows) {
        row.hidden = !hits.includes(row);
    }
    table.none.hidden = hits.length > 0;
    for (const chip of chips.querySelectorAll<HTMLElement>(".filter__chip")) {
        chip.setAttribute("aria-pressed", String(chip.dataset["group"] === group));
    }
    if (count !== null) {
        count.textContent = `${String(hits.length)} of ${String(table.rows.length)} streams`;
    }
};

const mountFilter = function mountFilter(hosts: FilterHosts): void {
    const rows = [...hosts.body.querySelectorAll<HTMLElement>("tr")];
    const none = emptyRow("No stream matches.", STREAM_COLUMNS);
    hosts.body.append(none);
    let group = ALL;
    const render = (): void => {
        showMatches(hosts, { none, rows }, group);
    };
    const groups = [ALL, ...new Set(rows.map((row) => row.dataset["group"] ?? ""))];
    hosts.chips.replaceChildren(
        ...groups.map((name) =>
            chipOf(name, () => {
                group = name;
                render();
            }),
        ),
    );
    hosts.input.addEventListener("input", render);
    render();
};

export const mountStreams = function mountStreams(root: HTMLElement): void {
    openEventsHere(root);
    const hosts = filterHostsOf(root);
    if (hosts !== null) {
        mountFilter(hosts);
    }
};
