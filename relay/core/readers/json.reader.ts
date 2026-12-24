export type JsonRecord = Readonly<Record<string, unknown>>;

export const isRecord = function isRecord(value: unknown): value is JsonRecord {
    return typeof value === "object" && value !== null && !Array.isArray(value);
};

export const field = function field(value: unknown, key: string): unknown {
    return isRecord(value) ? value[key] : undefined;
};

export const numberOf = function numberOf(value: unknown): number | null {
    return typeof value === "number" && Number.isFinite(value) ? value : null;
};

export const stringOf = function stringOf(value: unknown): string {
    return typeof value === "string" ? value : "";
};

export const listOf = function listOf(value: unknown): readonly unknown[] {
    return Array.isArray(value) ? value : [];
};

export const pick = function pick(value: unknown, path: string): unknown {
    return path.split(".").reduce<unknown>((node, key) => field(node, key), value);
};
