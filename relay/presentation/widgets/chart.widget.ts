import { HEIGHT, MARK, PAD, type Point, WIDTH, across, segments } from "../../core/converters/chart.converter.ts";
import { dateTime, shortTime } from "../../core/formatters/figure.formatter.ts";
import { field, listOf, numberOf } from "../../core/readers/json.reader.ts";
import { cell } from "../builders/element.builder.ts";

const SVG = "http://www.w3.org/2000/svg";
const FLOOR = 1e-9;

export interface ChartSpec {
    readonly title: string;
    readonly points: readonly Point[];
    readonly from: number;
    readonly to: number;
    readonly format: (value: number) => string;
    readonly peak: number | null;
    readonly partial: ReadonlySet<number>;
}

const svgElement = function svgElement(tag: string, attributes: Readonly<Record<string, number | string>>): Element {
    const element = document.createElementNS(SVG, tag);
    for (const [key, value] of Object.entries(attributes)) {
        element.setAttribute(key, String(value));
    }
    return element;
};

const tableHead = function tableHead(): HTMLTableSectionElement {
    const head = document.createElement("thead");
    const headRow = document.createElement("tr");
    for (const name of ["Time", "Value"]) {
        const header = cell("th", name);
        header.scope = "col";
        headRow.append(header);
    }
    head.append(headRow);
    return head;
};

const pointValue = function pointValue(spec: ChartSpec, point: Point): string {
    if (point.v === null) {
        return "No data";
    }
    const value = spec.format(point.v);
    return spec.partial.has(point.t) ? `${value}, down part of the step` : value;
};

const pointRow = function pointRow(spec: ChartSpec, point: Point): HTMLTableRowElement {
    const row = document.createElement("tr");
    row.append(cell("td", dateTime.format(new Date(point.t))), cell("td", pointValue(spec, point), "num"));
    return row;
};

const dataTable = function dataTable(spec: ChartSpec): HTMLDetailsElement {
    const details = document.createElement("details");
    details.className = "chart__data";
    details.append(cell("summary", "Show the data"));
    const table = document.createElement("table");
    const body = document.createElement("tbody");
    body.append(...spec.points.map((point) => pointRow(spec, point)));
    table.append(cell("caption", spec.title, "skip"), tableHead(), body);
    details.append(table);
    return details;
};

const chartCaption = function chartCaption(spec: ChartSpec, last: number | null): HTMLElement {
    const caption = document.createElement("figcaption");
    caption.className = "chart__head";
    caption.append(
        cell("span", spec.title, "card__label"),
        cell("span", last === null ? "-" : spec.format(last), "card__value"),
    );
    if (spec.peak !== null) {
        caption.append(cell("span", `Peak ${spec.format(spec.peak)}`, "chart__peak"));
    }
    if (spec.partial.size > 0) {
        caption.append(cell("span", `Steps down in part: ${String(spec.partial.size)}`, "chart__peak"));
    }
    return caption;
};

const chartPlot = function chartPlot(spec: ChartSpec, max: number): Element {
    const svg = svgElement("svg", {
        "aria-label": `${spec.title} over the selected range`,
        class: "chart__plot",
        role: "img",
        viewBox: `0 0 ${String(WIDTH)} ${String(HEIGHT)}`,
    });
    svg.append(
        svgElement("line", { class: "chart__axis", x1: PAD, x2: WIDTH - PAD, y1: HEIGHT - PAD, y2: HEIGHT - PAD }),
    );
    for (const run of segments(spec.points, spec.from, spec.to, max)) {
        svg.append(svgElement("polyline", { class: "chart__line", points: run.join(" ") }));
    }
    for (const step of spec.partial) {
        const x = across(step, spec.from, spec.to).toFixed(1);
        svg.append(
            svgElement("line", { class: "chart__down", x1: x, x2: x, y1: HEIGHT - PAD, y2: HEIGHT - PAD - MARK }),
        );
    }
    return svg;
};

const chartScale = function chartScale(spec: ChartSpec, max: number): HTMLElement {
    const scale = document.createElement("div");
    scale.className = "chart__scale";
    scale.append(
        cell("span", shortTime.format(new Date(spec.from))),
        cell("span", `Max ${spec.format(max)}`),
        cell("span", shortTime.format(new Date(spec.to))),
    );
    return scale;
};

export const lineChart = function lineChart(spec: ChartSpec): HTMLElement {
    const card = document.createElement("figure");
    card.className = "card chart";
    const values = spec.points.flatMap((point) => (point.v === null ? [] : [point.v]));
    const max = Math.max(...values, spec.peak ?? 0, FLOOR);
    const last = values.at(-1) ?? null;
    card.append(chartCaption(spec, last), chartPlot(spec, max), chartScale(spec, max), dataTable(spec));
    return card;
};

export interface Series {
    readonly title: string;
    readonly key: string;
    readonly withPeak: boolean;
    readonly format: (value: number) => string;
}

const seriesPoints = function seriesPoints(history: unknown, key: string): Point[] {
    return listOf(field(history, "samples")).map((sample) => ({
        t: numberOf(field(sample, "t")) ?? 0,
        v: (numberOf(field(sample, "nUp")) ?? 0) > 0 ? numberOf(field(sample, key)) : null,
    }));
};

const partialSteps = function partialSteps(history: unknown): ReadonlySet<number> {
    const steps = new Set<number>();
    for (const sample of listOf(field(history, "samples"))) {
        const up = numberOf(field(sample, "nUp")) ?? 0;
        const all = numberOf(field(sample, "n")) ?? 0;
        if (up > 0 && up < all) {
            steps.add(numberOf(field(sample, "t")) ?? 0);
        }
    }
    return steps;
};

export const seriesChart = function seriesChart(history: unknown, series: Series): HTMLElement {
    const spec: ChartSpec = {
        format: series.format,
        from: numberOf(field(history, "fromMs")) ?? 0,
        partial: partialSteps(history),
        peak: series.withPeak ? numberOf(field(field(history, "peaks"), series.key)) : null,
        points: seriesPoints(history, series.key),
        title: series.title,
        to: numberOf(field(history, "toMs")) ?? 0,
    };
    return lineChart(spec);
};
