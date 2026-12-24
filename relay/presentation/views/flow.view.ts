import { numberOf, pick } from "../../core/readers/json.reader.ts";
import { STATS_EVENT } from "./relay.view.ts";

const IN_CLASS = "flow--in";
const OUT_CLASS = "flow--out";

let lastIn: number | null = null;
let lastOut: number | null = null;

const pulse = function pulse(figure: HTMLElement, className: string): void {
    figure.classList.remove(className);
    figure.getBoundingClientRect();
    figure.classList.add(className);
};

const onStats = function onStats(stats: unknown): void {
    const accepted = numberOf(pick(stats, "totals.eventsAccepted"));
    const delivered = numberOf(pick(stats, "totals.eventsDelivered"));
    const grewIn = accepted !== null && lastIn !== null && accepted > lastIn;
    const grewOut = delivered !== null && lastOut !== null && delivered > lastOut;
    lastIn = accepted;
    lastOut = delivered;
    for (const figure of document.querySelectorAll<HTMLElement>("[data-flow=live]")) {
        if (grewIn) {
            pulse(figure, IN_CLASS);
        }
        if (grewOut) {
            pulse(figure, OUT_CLASS);
        }
    }
};

export const watchFlow = function watchFlow(): void {
    document.addEventListener(STATS_EVENT, (event) => {
        if (event instanceof CustomEvent) {
            onStats(event.detail);
        }
    });
    document.addEventListener("animationend", (event) => {
        if (event.target instanceof HTMLElement && event.target.matches("[data-flow=live] .flow__node")) {
            event.target.closest("[data-flow]")?.classList.remove(IN_CLASS, OUT_CLASS);
        }
    });
};
