import {
    bytes,
    decimal,
    duration,
    format,
    label,
    number,
    perSecond,
    share,
} from "../../core/formatters/figure.formatter.ts";
import { cell, emptyRow } from "../builders/element.builder.ts";
import { isRecord, numberOf, pick } from "../../core/readers/json.reader.ts";

const FULL_WIDTH = 100;

type UnitFormat = readonly [suffix: string, render: (value: number) => string];

const UNIT_SUFFIXES: readonly UnitFormat[] = [
    ["Seconds", duration],
    ["BytesMax", bytes],
    ["PerSecond", perSecond],
];

const unitOf = function unitOf(key: string): UnitFormat | undefined {
    return UNIT_SUFFIXES.find(([suffix]) => key.endsWith(suffix));
};

const plainValue = function plainValue(key: string, value: number): string {
    const unit = unitOf(key);
    return unit === undefined ? decimal.format(value) : unit[1](value);
};

const plainLabel = function plainLabel(key: string): string {
    const unit = unitOf(key);
    return label(unit === undefined ? key : key.slice(0, -unit[0].length));
};

const entriesOf = function entriesOf(map: unknown): [string, number][] {
    if (!isRecord(map)) {
        return [];
    }
    return Object.entries(map).map(([key, value]): [string, number] => [key, numberOf(value) ?? 0]);
};

const byCountDescending = function byCountDescending(
    a: readonly [string, number],
    b: readonly [string, number],
): number {
    return b[1] - a[1];
};

const layouts = new WeakMap<HTMLElement, string>();

const keepsLayout = function keepsLayout(host: HTMLElement, entries: readonly (readonly [string, number])[]): boolean {
    const layout = entries.map(([key]) => key).join("\n");
    const kept = layouts.get(host) === layout;
    layouts.set(host, layout);
    return kept;
};

const setText = function setText(element: Node | null, text: string): void {
    if (element !== null && element.textContent !== text) {
        element.textContent = text;
    }
};

const mapValue = function mapValue(plain: boolean, key: string, value: number): string {
    return plain ? plainValue(key, value) : number.format(value);
};

const mapName = function mapName(plain: boolean, key: string): string {
    return plain ? plainLabel(key) : label(key);
};

const mapRow = function mapRow(plain: boolean, key: string, value: number): HTMLTableRowElement {
    const row = document.createElement("tr");
    row.dataset["key"] = key;
    const name = cell(plain ? "th" : "td", mapName(plain, key));
    if (plain) {
        name.scope = "row";
    }
    row.append(name, cell("td", mapValue(plain, key, value), "num"));
    return row;
};

const renderMap = function renderMap(body: HTMLElement, map: unknown): void {
    const plain = body.hasAttribute("data-plain");
    const entries = entriesOf(map);
    if (!plain) {
        entries.sort(byCountDescending);
    }
    if (keepsLayout(body, entries)) {
        entries.forEach(([key, value], index) => {
            const row = body.children[index];
            setText(row?.firstElementChild?.firstChild ?? null, mapName(plain, key));
            setText(row?.lastElementChild ?? null, mapValue(plain, key, value));
        });
        return;
    }
    if (entries.length === 0) {
        body.replaceChildren(emptyRow(body.dataset["empty"] ?? "None yet", 2));
        return;
    }
    body.replaceChildren(...entries.map(([key, value]) => mapRow(plain, key, value)));
};

interface MixScale {
    readonly total: number;
    readonly max: number;
}

const barWidth = function barWidth(value: number, scale: MixScale): string {
    return `${String((value / scale.max) * FULL_WIDTH)}%`;
};

const shareOf = function shareOf(value: number, scale: MixScale): string {
    return share.format(scale.total > 0 ? value / scale.total : 0);
};

const updateMixItem = function updateMixItem(item: Element, key: string, value: number, scale: MixScale): void {
    setText(item.querySelector(".mix__name"), label(key));
    setText(item.querySelector(".mix__count"), number.format(value));
    setText(item.querySelector(".mix__share"), shareOf(value, scale));
    const bar = item.querySelector<HTMLElement>(".mix__bar");
    if (bar !== null) {
        bar.style.width = barWidth(value, scale);
    }
};

const mixItem = function mixItem(key: string, value: number, scale: MixScale): HTMLLIElement {
    const item = document.createElement("li");
    item.className = "mix__item";
    const bar = document.createElement("span");
    bar.className = "mix__bar";
    bar.style.width = barWidth(value, scale);
    item.append(
        cell("span", label(key), "mix__name"),
        cell("span", number.format(value), "mix__count"),
        cell("span", shareOf(value, scale), "mix__share"),
        bar,
    );
    return item;
};

const renderMix = function renderMix(list: HTMLElement, map: unknown): void {
    const entries = entriesOf(map).sort(byCountDescending);
    const top = entries[0]?.[1] ?? 0;
    const scale: MixScale = { max: top > 0 ? top : 1, total: entries.reduce((sum, [, value]) => sum + value, 0) };
    if (keepsLayout(list, entries)) {
        entries.forEach(([key, value], index) => {
            const item = list.children[index];
            if (item !== undefined) {
                updateMixItem(item, key, value, scale);
            }
        });
        return;
    }
    if (entries.length === 0) {
        list.replaceChildren(cell("li", "None yet", "empty"));
        return;
    }
    list.replaceChildren(...entries.map(([key, value]) => mixItem(key, value, scale)));
};

export const paint = function paint(root: ParentNode, stats: unknown): void {
    for (const element of root.querySelectorAll<HTMLElement>(".card__label")) {
        element.title = element.textContent;
    }
    if (stats === null) {
        return;
    }
    for (const element of root.querySelectorAll<HTMLElement>("[data-k]")) {
        setText(element, format(pick(stats, element.dataset["k"] ?? ""), element.dataset["f"]));
    }
    for (const body of root.querySelectorAll<HTMLElement>("[data-map]")) {
        renderMap(body, pick(stats, body.dataset["map"] ?? ""));
    }
    for (const list of root.querySelectorAll<HTMLElement>("[data-mix]")) {
        renderMix(list, pick(stats, list.dataset["mix"] ?? ""));
    }
};
