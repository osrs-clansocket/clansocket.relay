import {play} from "./seq.ts";
import {hashParam} from "./tabs.ts";

const STEP_PARAM = "step";

function stepsOf (guide: HTMLElement): HTMLElement[] {

    return [...guide.querySelectorAll<HTMLElement>("[data-step]")];

}

function remember (name: string): void {

    const [tab = ""] = location.hash.slice(1).split("?");
    history.replaceState(
        null,
        "",
        `#${tab}?${STEP_PARAM}=${encodeURIComponent(name)}`
    );

}

function pagerButton (text: string, className: string): HTMLButtonElement {

    const button = document.createElement("button");
    button.type = "button";
    button.className = `button ${className}`;
    button.textContent = text;
    return button;

}

function show (guide: HTMLElement, index: number, moved: boolean): void {

    const steps = stepsOf(guide);
    const at = Math.min(
        Math.max(
            index,
            0
        ),
        steps.length - 1
    );
    steps.forEach((step, i) => {

        step.hidden = i !== at;

    });
    for (const [
        i,
        item
    ] of [...guide.querySelectorAll<HTMLButtonElement>(".guide__item")].entries()) {

        if (i === at) {

            item.setAttribute(
                "aria-current",
                "step"
            );

        } else {

            item.removeAttribute("aria-current");

        }
        item.classList.toggle(
            "is-done",
            i < at
        );

    }
    const prev = guide.querySelector<HTMLButtonElement>(".guide__prev");
    const next = guide.querySelector<HTMLButtonElement>(".guide__next");
    const current = steps[at];
    if (prev !== null) {

        prev.disabled = at === 0;

    }
    if (next !== null) {

        next.disabled = at === steps.length - 1;
        next.textContent = at === steps.length - 1
            ? "Done"
            : `Next: ${steps[at + 1]?.dataset["title"] ?? ""}`;

    }
    guide.dataset["at"] = String(at);
    if (current === undefined || !moved) {

        return;

    }
    remember(current.dataset["step"] ?? "");
    current.querySelector<HTMLElement>("h3")?.focus();
    guide.scrollIntoView({"block": "start"});
    for (const figure of current.querySelectorAll<HTMLElement>("[data-seq]")) {

        play(figure);

    }

}

function index (guide: HTMLElement): void {

    const list = guide.querySelector("[data-guide-index]");
    if (list === null) {

        return;

    }
    list.replaceChildren(...stepsOf(guide).map((step, i) => {

        const item = document.createElement("li");
        const button = document.createElement("button");
        button.type = "button";
        button.className = "guide__item";
        const number = document.createElement("span");
        number.className = "guide__num";
        number.textContent = String(i + 1);
        button.append(
            number,
            step.dataset["title"] ?? ""
        );
        button.addEventListener(
            "click",
            () => {

                show(
                    guide,
                    i,
                    true
                );

            }
        );
        item.append(button);
        return item;

    }));

}

function pager (guide: HTMLElement): void {

    const body = guide.querySelector(".guide__body");
    if (body === null || body.querySelector(".guide__pager") !== null) {

        return;

    }
    const prev = pagerButton(
        "Back",
        "guide__prev"
    );
    const next = pagerButton(
        "Next",
        "guide__next"
    );
    prev.addEventListener(
        "click",
        () => {

            show(
                guide,
                Number(guide.dataset["at"]) - 1,
                true
            );

        }
    );
    next.addEventListener(
        "click",
        () => {

            show(
                guide,
                Number(guide.dataset["at"]) + 1,
                true
            );

        }
    );
    const bar = document.createElement("div");
    bar.className = "guide__pager";
    bar.append(
        prev,
        next
    );
    body.append(bar);

}

export function mountGuide (root: HTMLElement): void {

    for (const guide of root.querySelectorAll<HTMLElement>("[data-guide]")) {

        for (const heading of guide.querySelectorAll<HTMLElement>("[data-step] > h3")) {

            heading.tabIndex = -1;

        }
        index(guide);
        pager(guide);
        const wanted = hashParam(STEP_PARAM);
        const start = stepsOf(guide).findIndex((step) => step.dataset["step"] === wanted);
        guide.classList.add("guide--live");
        show(
            guide,
            Math.max(
                start,
                0
            ),
            false
        );

    }

}
