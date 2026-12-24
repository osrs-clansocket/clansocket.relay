const STALE_AFTER_MS = 5000;

export interface FigureSink {
    readonly received: (figures: unknown) => void;
    readonly stale: () => void;
}

let staleTimer = 0;

export const connect = function connect(sink: FigureSink): void {
    const source = new EventSource("/v1/stats/stream");
    source.addEventListener("stats", (event) => {
        const data: unknown = event.data;
        if (typeof data === "string") {
            const parsed: unknown = JSON.parse(data);
            window.clearTimeout(staleTimer);
            staleTimer = 0;
            sink.received(parsed);
        }
    });
    source.addEventListener("error", () => {
        if (staleTimer === 0) {
            staleTimer = window.setTimeout(sink.stale, STALE_AFTER_MS);
        }
    });
};
