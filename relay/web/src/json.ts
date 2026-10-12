export type JsonRecord = Readonly<Record<string, unknown>>;

export function isRecord(value: unknown): value is JsonRecord {
    return typeof value === "object" && value !== null && !Array.isArray(value);
}

export function field(value: unknown, key: string): unknown {
    return isRecord(value) ? value[key] : undefined;
}

export function numberOf(value: unknown): number | null {
    return typeof value === "number" && Number.isFinite(value) ? value : null;
}

export function stringOf(value: unknown): string {
    return typeof value === "string" ? value : "";
}

export function listOf(value: unknown): readonly unknown[] {
    return Array.isArray(value) ? value : [];
}

export function pick(value: unknown, path: string): unknown {
    return path.split(".").reduce<unknown>((node, key) => field(node, key), value);
}

export async function getJSON(url: string): Promise<unknown> {
    const response = await fetch(url, { headers: { Accept: "application/json" } });
    if (!response.ok) {
        throw new Error(`${url}: ${String(response.status)}`);
    }
    const body: unknown = await response.json();
    return body;
}
