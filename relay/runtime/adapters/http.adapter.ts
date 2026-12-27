const PATIENCE_MS = 15_000;

export const getJSON = async function getJSON(url: string): Promise<unknown> {
    const response = await fetch(url, {
        headers: { Accept: "application/json" },
        signal: AbortSignal.timeout(PATIENCE_MS),
    });
    if (!response.ok) {
        throw new Error(`${url}: ${String(response.status)}`);
    }
    const body: unknown = await response.json();
    return body;
};

export const getText = async function getText(url: string): Promise<string> {
    const response = await fetch(url, { signal: AbortSignal.timeout(PATIENCE_MS) });
    if (!response.ok) {
        throw new Error(`${url}: ${String(response.status)}`);
    }
    return response.text();
};
