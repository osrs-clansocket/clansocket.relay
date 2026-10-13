import {cell, emptyRow} from "./dom.ts";
import {bytes, decimal, duration, format, label, number, perSecond, share} from "./format.ts";
import {isRecord, numberOf, pick} from "./json.ts";

const STALE_AFTER_MS = 5000;
const TICK_MS = 1000;
const MS_PER_SECOND = 1000;
const FULL_WIDTH = 100;

export const STATS_EVENT = "relay-stats";

let latest: unknown = null;
let staleTimer = 0;

type UnitFormat = readonly [suffix: string, render: (value: number) => string];

const UNIT_SUFFIXES: readonly UnitFormat[] = [
    [
        "Seconds",
        duration
    ],
    [
        "BytesMax",
        bytes
    ],
    [
        "PerSecond",
        perSecond
    ]
];

function unitOf (key: string): UnitFormat | undefined {

    return UNIT_SUFFIXES.find(([suffix]) => key.endsWith(suffix));

}

function plainValue (key: string, value: number): string {

    const unit = unitOf(key);
    return unit === undefined
        ? decimal.format(value)
        : unit[1](value);

}

function plainLabel (key: string): string {

    const unit = unitOf(key);
    return label(unit === undefined
        ? key
        : key.slice(
            0,
            -unit[0].length
        ));

}

function entriesOf (map: unknown): [string, number][] {

    if (!isRecord(map)) {

        return [];

    }
    return Object.entries(map).map(([
        key,
        value
    ]): [string, number] => [
        key,
        numberOf(value) ?? 0
    ]);

}

function byCountDescending (a: readonly [string, number], b: readonly [string, number]): number {

    return b[1] - a[1];

}

const layouts = new WeakMap<HTMLElement, string>();

function keepsLayout (host: HTMLElement, entries: readonly (readonly [string, number])[]): boolean {

    const layout = entries.map(([key]) => key).join("\n");
    const kept = layouts.get(host) === layout;
    layouts.set(
        host,
        layout
    );
    return kept;

}

function setText (element: Element | null, text: string): void {

    if (element !== null && element.textContent !== text) {

        element.textContent = text;

    }

}

function renderMap (body: HTMLElement, map: unknown): void {

    const plain = body.hasAttribute("data-plain");
    const entries = entriesOf(map);
    if (!plain) {

        entries.sort(byCountDescending);

    }
    if (keepsLayout(
        body,
        entries
    )) {

        entries.forEach(([
            key,
            value
        ], index) => {

            setText(
                body.children[index]?.lastElementChild ?? null,
                plain
                    ? plainValue(
                        key,
                        value
                    )
                    : number.format(value)
            );

        });
        return;

    }
    if (entries.length === 0) {

        body.replaceChildren(emptyRow(
            body.dataset["empty"] ?? "None yet",
            2
        ));
        return;

    }
    body.replaceChildren(...entries.map(([
        key,
        value
    ]) => {

        const row = document.createElement("tr");
        row.dataset["key"] = key;
        const name = cell(
            plain
                ? "th"
                : "td",
            plain
                ? plainLabel(key)
                : label(key)
        );
        if (plain) {

            name.scope = "row";

        }
        row.append(
            name,
            cell(
                "td",
                plain
                    ? plainValue(
                        key,
                        value
                    )
                    : number.format(value),
                "num"
            )
        );
        return row;

    }));

}

function renderMix (list: HTMLElement, map: unknown): void {

    const entries = entriesOf(map).sort(byCountDescending);
    const total = entries.reduce(
        (sum, [, value]) => sum + value,
        0
    );
    const top = entries[0]?.[1] ?? 0;
    const max = top > 0
        ? top
        : 1;
    if (keepsLayout(
        list,
        entries
    )) {

        entries.forEach(([, value], index) => {

            const item = list.children[index];
            if (item === undefined) {

                return;

            }
            setText(
                item.querySelector(".mix__count"),
                number.format(value)
            );
            setText(
                item.querySelector(".mix__share"),
                share.format(total > 0
                    ? value / total
                    : 0)
            );
            const bar = item.querySelector<HTMLElement>(".mix__bar");
            if (bar !== null) {

                bar.style.width = `${String(value / max * FULL_WIDTH)}%`;

            }

        });
        return;

    }
    if (entries.length === 0) {

        list.replaceChildren(cell(
            "li",
            "None yet",
            "empty"
        ));
        return;

    }
    list.replaceChildren(...entries.map(([
        key,
        value
    ]) => {

        const item = document.createElement("li");
        item.className = "mix__item";
        const bar = document.createElement("span");
        bar.className = "mix__bar";
        bar.style.width = `${String(value / max * FULL_WIDTH)}%`;
        item.append(
            cell(
                "span",
                label(key),
                "mix__name"
            ),
            cell(
                "span",
                number.format(value),
                "mix__count"
            ),
            cell(
                "span",
                share.format(total > 0
                    ? value / total
                    : 0),
                "mix__share"
            ),
            bar
        );
        return item;

    }));

}

export function paint (root: ParentNode): void {

    for (const element of root.querySelectorAll<HTMLElement>(".card__label")) {

        element.title = element.textContent;

    }
    if (latest === null) {

        return;

    }
    for (const element of root.querySelectorAll<HTMLElement>("[data-k]")) {

        setText(
            element,
            format(
                pick(
                    latest,
                    element.dataset["k"] ?? ""
                ),
                element.dataset["f"]
            )
        );

    }
    for (const body of root.querySelectorAll<HTMLElement>("[data-map]")) {

        renderMap(
            body,
            pick(
                latest,
                body.dataset["map"] ?? ""
            )
        );

    }
    for (const list of root.querySelectorAll<HTMLElement>("[data-mix]")) {

        renderMix(
            list,
            pick(
                latest,
                list.dataset["mix"] ?? ""
            )
        );

    }

}

function tickUptime (): void {

    const startedAt = numberOf(pick(
        latest,
        "relay.startedAtMs"
    ));
    const target = document.querySelector("[data-uptime]");
    if (startedAt === null || target === null || document.body.classList.contains("stale")) {

        return;

    }
    target.textContent = duration((Date.now() - startedAt) / MS_PER_SECOND);

}

function setStatus (state: "good" | "bad", text: string): void {

    const pill = document.getElementById("status");
    if (pill === null) {

        return;

    }
    pill.className = `pill pill--${state}`;
    pill.textContent = text;

}

function receive (stats: unknown): void {

    window.clearTimeout(staleTimer);
    staleTimer = 0;
    latest = stats;
    document.body.classList.remove(
        "loading",
        "stale"
    );
    paint(document);
    document.dispatchEvent(new CustomEvent(
        STATS_EVENT,
        {"detail": stats}
    ));
    tickUptime();
    setStatus(
        "good",
        "Online"
    );

}

function markStale (): void {

    document.body.classList.add("stale");
    setStatus(
        "bad",
        "Unreachable"
    );

}

export function connect (): void {

    const source = new EventSource("/v1/stats/stream");
    source.addEventListener(
        "stats",
        (event) => {

            const data: unknown = event.data;
            if (typeof data === "string") {

                const parsed: unknown = JSON.parse(data);
                receive(parsed);

            }

        }
    );
    source.addEventListener(
        "error",
        () => {

            if (staleTimer === 0) {

                staleTimer = window.setTimeout(
                    markStale,
                    STALE_AFTER_MS
                );

            }

        }
    );
    window.setInterval(
        tickUptime,
        TICK_MS
    );

}
