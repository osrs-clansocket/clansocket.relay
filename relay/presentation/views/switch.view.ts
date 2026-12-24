import { button, cell, emptyRow } from "../builders/element.builder.ts";
import { field, listOf, stringOf } from "../../core/readers/json.reader.ts";
import { getJSON } from "../../runtime/adapters/http.adapter.ts";

interface Stream {
    readonly group: string;
    readonly name: string;
    readonly sends: string;
    readonly events: readonly string[];
}

const ALL = "All";
const STREAM_COLUMNS = 4;
const ALWAYS_COLUMNS = 3;

const streamOf = function streamOf(value: unknown): Stream {
    return {
        events: listOf(field(value, "events")).map(stringOf),
        group: stringOf(field(value, "group")),
        name: stringOf(field(value, "name")),
        sends: stringOf(field(value, "sends")),
    };
};

const eventsCell = function eventsCell(events: readonly string[]): HTMLTableCellElement {
    const data = document.createElement("td");
    for (const [i, event] of events.entries()) {
        if (i > 0) {
            data.append(", ");
        }
        const link = document.createElement("a");
        link.href = `#api?event=${encodeURIComponent(event)}`;
        link.append(cell("code", event));
        data.append(link);
    }
    return data;
};

const row = function row(stream: Stream, withGroup: boolean): HTMLTableRowElement {
    const tr = document.createElement("tr");
    tr.append(cell("td", stream.name));
    if (withGroup) {
        tr.append(cell("td", stream.group));
    }
    tr.append(cell("td", stream.sends), eventsCell(stream.events));
    return tr;
};

const matches = function matches(stream: Stream, text: string, group: string): boolean {
    if (group !== ALL && stream.group !== group) {
        return false;
    }
    const needle = text.trim().toLowerCase();
    return (
        needle === "" ||
        [stream.name, stream.group, stream.sends, ...stream.events].some((part) => part.toLowerCase().includes(needle))
    );
};

const chip = function chip(label: string, onPick: () => void): HTMLButtonElement {
    const control = button(label, "filter__chip");
    control.dataset["group"] = label;
    control.addEventListener("click", onPick);
    return control;
};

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

const pressChips = function pressChips(chips: HTMLElement, group: string): void {
    for (const control of chips.querySelectorAll<HTMLButtonElement>(".filter__chip")) {
        control.setAttribute("aria-pressed", String(control.dataset["group"] === group));
    }
};

const renderStreams = function renderStreams(hosts: FilterHosts, streams: readonly Stream[], group: string): void {
    const shown = streams.filter((stream) => matches(stream, hosts.input.value, group));
    const rows =
        shown.length > 0 ? shown.map((stream) => row(stream, true)) : [emptyRow("No stream matches.", STREAM_COLUMNS)];
    hosts.body.replaceChildren(...rows);
    pressChips(hosts.chips, group);
    if (hosts.count !== null) {
        hosts.count.textContent = `${String(shown.length)} of ${String(streams.length)} streams`;
    }
};

const mountFilter = function mountFilter(root: HTMLElement, streams: readonly Stream[]): void {
    const hosts = filterHostsOf(root);
    if (hosts === null) {
        return;
    }
    let group = ALL;
    const render = (): void => {
        renderStreams(hosts, streams, group);
    };
    const { chips, input } = hosts;
    const groups = [ALL, ...new Set(streams.map((stream) => stream.group))];
    chips.replaceChildren(
        ...groups.map((name) =>
            chip(name, () => {
                group = name;
                render();
            }),
        ),
    );
    input.addEventListener("input", render);
    render();
};

export const mountStreams = async function mountStreams(root: HTMLElement): Promise<void> {
    const always = root.querySelector<HTMLElement>('[data-streams="always"]');
    if (always === null) {
        return;
    }
    try {
        const data = await getJSON("/assets/switch.asset.json");
        always.replaceChildren(...listOf(field(data, "always")).map((value) => row(streamOf(value), false)));
        mountFilter(root, listOf(field(data, "streams")).map(streamOf));
    } catch {
        always.replaceChildren(emptyRow("The stream list is unavailable right now.", ALWAYS_COLUMNS));
    }
};
