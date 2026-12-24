import { dateTime, label } from "../../core/formatters/figure.formatter.ts";
import { field, numberOf, stringOf } from "../../core/readers/json.reader.ts";
import { incidentLength } from "../../core/rules/incident.rule.ts";
import { cell } from "./element.builder.ts";

export const incidentRow = function incidentRow(
    incident: unknown,
    nowMs: number,
    withEnd: boolean,
): HTMLTableRowElement {
    const row = document.createElement("tr");
    row.append(cell("td", dateTime.format(new Date(numberOf(field(incident, "startMs")) ?? 0))));
    if (withEnd) {
        const end = numberOf(field(incident, "endMs"));
        row.append(cell("td", end === null ? "Ongoing" : dateTime.format(new Date(end))));
    }
    row.append(
        cell("td", incidentLength(incident, nowMs), "num"),
        cell("td", label(stringOf(field(incident, "cause")))),
    );
    return row;
};
