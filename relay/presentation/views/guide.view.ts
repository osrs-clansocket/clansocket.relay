import { button, cell, markCurrent } from "../builders/element.builder.ts";
import { hashParam } from "../../runtime/resolvers/tab.resolver.ts";
import { play } from "./sequence.view.ts";

const STEP_PARAM = "step";

const stepsOf = function stepsOf(guide: HTMLElement): HTMLElement[] {
    return [...guide.querySelectorAll<HTMLElement>("[data-step]")];
};

const remember = function remember(name: string): void {
    const [tab = ""] = location.hash.slice(1).split("?");
    history.replaceState(null, "", `#${tab}?${STEP_PARAM}=${encodeURIComponent(name)}`);
};

const markSteps = function markSteps(guide: HTMLElement, steps: readonly HTMLElement[], at: number): void {
    steps.forEach((step, i) => {
        step.hidden = i !== at;
    });
    const items = [...guide.querySelectorAll<HTMLButtonElement>(".guide__item")];
    markCurrent(items, (_item, i) => i === at, "step");
    items.forEach((item, i) => {
        item.classList.toggle("is-done", i < at);
    });
};

const setPager = function setPager(guide: HTMLElement, steps: readonly HTMLElement[], at: number): void {
    const prev = guide.querySelector<HTMLButtonElement>(".guide__prev");
    const next = guide.querySelector<HTMLButtonElement>(".guide__next");
    const last = at === steps.length - 1;
    if (prev !== null) {
        prev.disabled = at === 0;
    }
    if (next !== null) {
        next.disabled = last;
        next.textContent = last ? "Done" : `Next: ${steps[at + 1]?.dataset["title"] ?? ""}`;
    }
};

const show = function show(guide: HTMLElement, index: number, moved: boolean): void {
    const steps = stepsOf(guide);
    const at = Math.min(Math.max(index, 0), steps.length - 1);
    markSteps(guide, steps, at);
    setPager(guide, steps, at);
    guide.dataset["at"] = String(at);
    const current = steps[at];
    if (current === undefined || !moved) {
        return;
    }
    remember(current.dataset["step"] ?? "");
    current.querySelector<HTMLElement>("h3")?.focus();
    guide.scrollIntoView({ block: "start" });
    for (const figure of current.querySelectorAll<HTMLElement>("[data-seq]")) {
        play(figure);
    }
};

const index = function index(guide: HTMLElement): void {
    const list = guide.querySelector("[data-guide-index]");
    if (list === null) {
        return;
    }
    list.replaceChildren(
        ...stepsOf(guide).map((step, i) => {
            const item = document.createElement("li");
            const entry = button("", "guide__item");
            entry.append(cell("span", String(i + 1), "guide__num"), step.dataset["title"] ?? "");
            entry.addEventListener("click", () => {
                show(guide, i, true);
            });
            item.append(entry);
            return item;
        }),
    );
};

const pager = function pager(guide: HTMLElement): void {
    const body = guide.querySelector(".guide__body");
    if (body?.querySelector(".guide__pager") !== null) {
        return;
    }
    const prev = button("Back", "button guide__prev");
    const next = button("Next", "button guide__next");
    prev.addEventListener("click", () => {
        show(guide, Number(guide.dataset["at"]) - 1, true);
    });
    next.addEventListener("click", () => {
        show(guide, Number(guide.dataset["at"]) + 1, true);
    });
    const bar = document.createElement("div");
    bar.className = "guide__pager";
    bar.append(prev, next);
    body.append(bar);
};

export const mountGuide = function mountGuide(root: HTMLElement): void {
    for (const guide of root.querySelectorAll<HTMLElement>("[data-guide]")) {
        for (const heading of guide.querySelectorAll<HTMLElement>("[data-step] > h3")) {
            heading.tabIndex = -1;
        }
        index(guide);
        pager(guide);
        const wanted = hashParam(STEP_PARAM);
        const start = stepsOf(guide).findIndex((step) => step.dataset["step"] === wanted);
        guide.classList.add("guide--live");
        show(guide, Math.max(start, 0), false);
    }
};
