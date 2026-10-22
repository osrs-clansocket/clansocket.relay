import { dateTime, shortTime } from "./format.ts";
import { cell } from "./dom.ts";

const SVG = "http://www.w3.org/2000/svg";
const WIDTH = 600;
const HEIGHT = 140;
const PAD = 4;
const FLOOR = 1e-9;

export interface Point {
    readonly t: number;
    readonly v: number | null;
}

export interface ChartSpec {
    readonly title: string;
    readonly points: readonly Point[];
    readonly from: number;
    readonly to: number;
    readonly format: (value: number) => string;
    readonly peak: number | null;
}

const svgElement = function svgElement(tag: string, attributes: Readonly<Record<string, number | string>>): Element {
    const element = document.createElementNS(SVG, tag);
    for (const [key, value] of Object.entries(attributes)) {
        element.setAttribute(key, String(value));
    }
    return element;
};

const segments = function segments(points: readonly Point[], from: number, to: number, max: number): string[][] {
    const x = (t: number): number => PAD + ((t - from) / Math.max(to - from, 1)) * (WIDTH - 2 * PAD);
    const y = (v: number): number => HEIGHT - PAD - (v / max) * (HEIGHT - 2 * PAD);
    const runs: string[][] = [];
    let run: string[] = [];
    for (const point of points) {
        if (point.v === null) {
            if (run.length > 0) {
                runs.push(run);
            }
            run = [];
            continue;
        }
        run.push(`${x(point.t).toFixed(1)},${y(point.v).toFixed(1)}`);
    }
    if (run.length > 0) {
        runs.push(run);
    }
    return runs;
};

const dataTable = function dataTable(spec: ChartSpec): HTMLDetailsElement {
    const details = document.createElement("details");
    details.className = "chart__data";
    details.append(cell("summary", "Show the data"));
    const table = document.createElement("table");
    const head = document.createElement("thead");
    const headRow = document.createElement("tr");
    for (const name of ["Time", "Value"]) {
        const header = cell("th", name);
        header.scope = "col";
        headRow.append(header);
    }
    head.append(headRow);
    const body = document.createElement("tbody");
    body.append(
        ...spec.points.map((point) => {
            const row = document.createElement("tr");
            row.append(
                cell("td", dateTime.format(new Date(point.t))),
                cell("td", point.v === null ? "No data" : spec.format(point.v), "num"),
            );
            return row;
        }),
    );
    table.append(cell("caption", spec.title, "skip"), head, body);
    details.append(table);
    return details;
};

export const lineChart = function lineChart(spec: ChartSpec): HTMLElement {
    const card = document.createElement("figure");
    card.className = "card chart";
    const values = spec.points.flatMap((point) => (point.v === null ? [] : [point.v]));
    const max = Math.max(...values, spec.peak ?? 0, FLOOR);
    const last = values.at(-1) ?? null;

    const caption = document.createElement("figcaption");
    caption.className = "chart__head";
    caption.append(
        cell("span", spec.title, "card__label"),
        cell("span", last === null ? "-" : spec.format(last), "card__value"),
    );
    if (spec.peak !== null) {
        caption.append(cell("span", `Peak ${spec.format(spec.peak)}`, "chart__peak"));
    }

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

    const scale = document.createElement("div");
    scale.className = "chart__scale";
    scale.append(
        cell("span", shortTime.format(new Date(spec.from))),
        cell("span", `Max ${spec.format(max)}`),
        cell("span", shortTime.format(new Date(spec.to))),
    );

    card.append(caption, svg, scale, dataTable(spec));
    return card;
};
