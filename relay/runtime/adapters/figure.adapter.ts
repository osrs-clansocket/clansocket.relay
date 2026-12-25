const STALE_AFTER_MS = 5000;
const SILENT_AFTER_MS = 75000;

export interface FigureSink {
    readonly received: (figures: unknown) => void;
    readonly stale: () => void;
    readonly live: () => void;
}

let staleTimer = 0;
let silentTimer = 0;

const heard = function heard(sink: FigureSink): void {
    window.clearTimeout(staleTimer);
    staleTimer = 0;
    window.clearTimeout(silentTimer);
    silentTimer = window.setTimeout(sink.stale, SILENT_AFTER_MS);
};

export const connect = function connect(sink: FigureSink): void {
    const source = new EventSource("/v1/stats/stream");
    source.addEventListener("stats", (event) => {
        const data: unknown = event.data;
        if (typeof data === "string") {
            const parsed: unknown = JSON.parse(data);
            heard(sink);
            sink.received(parsed);
        }
    });
    source.addEventListener("alive", () => {
        heard(sink);
        sink.live();
    });
    source.addEventListener("error", () => {
        if (staleTimer === 0) {
            staleTimer = window.setTimeout(sink.stale, STALE_AFTER_MS);
        }
    });
};
