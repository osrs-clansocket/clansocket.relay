import { duration } from "../../core/formatters/figure.formatter.ts";
import { field, numberOf, stringOf } from "../../core/readers/json.reader.ts";

const MS_PER_SECOND = 1000;
const RESTART = "restart";

export const isRestart = function isRestart(incident: unknown): boolean {
    return stringOf(field(incident, "cause")) === RESTART;
};

export const incidentLength = function incidentLength(incident: unknown, nowMs: number): string {
    if (isRestart(incident)) {
        return "-";
    }
    const start = numberOf(field(incident, "startMs")) ?? 0;
    const end = numberOf(field(incident, "endMs")) ?? nowMs;
    return duration((end - start) / MS_PER_SECOND);
};
