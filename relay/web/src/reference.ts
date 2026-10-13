import {mountCode} from "./code.ts";
import {cell} from "./dom.ts";
import {hashParam} from "./tabs.ts";

function index (root: HTMLElement, host: HTMLElement): void {

    const list = root.querySelector("[data-api-index]");
    if (list === null) {

        return;

    }
    list.replaceChildren(...[...host.querySelectorAll<HTMLElement>("h3[data-index]")].map((heading) => {

        const item = document.createElement("li");
        const button = document.createElement("button");
        button.type = "button";
        button.className = "api__link";
        button.textContent = heading.textContent;
        button.addEventListener(
            "click",
            () => {

                heading.scrollIntoView({"block": "start"});

            }
        );
        item.append(button);
        return item;

    }));

}

function search (root: HTMLElement, host: HTMLElement): void {

    const input = root.querySelector<HTMLInputElement>("[data-api-search]");
    const count = root.querySelector<HTMLElement>("[data-api-count]");
    if (input === null) {

        return;

    }
    const entries = [...host.querySelectorAll<HTMLDetailsElement>("[data-search]")];
    input.addEventListener(
        "input",
        () => {

            const needle = input.value.trim().toLowerCase();
            let shown = 0;
            for (const entry of entries) {

                const hit = needle === "" || (entry.textContent ?? "").toLowerCase().includes(needle);
                entry.hidden = !hit;
                entry.open = hit && needle.length > 2;
                shown += hit
                    ? 1
                    : 0;

            }
            if (count !== null) {

                count.textContent = needle === ""
                    ? ""
                    : `${String(shown)} of ${String(entries.length)} routes and events`;

            }

        }
    );

}

function reveal (host: HTMLElement): void {

    const event = hashParam("event");
    if (event === null) {

        return;

    }
    const target = host.querySelector<HTMLDetailsElement>(`#event-${CSS.escape(event)}`);
    if (target !== null) {

        target.open = true;
        window.requestAnimationFrame(() => {

            target.scrollIntoView({"block": "start"});

        });

    }

}

export async function mountReference (root: HTMLElement): Promise<void> {

    const host = root.querySelector<HTMLElement>("[data-contract]");
    if (host === null) {

        return;

    }
    try {

        const response = await fetch("/assets/contract.generated.html");
        if (!response.ok) {

            throw new Error(String(response.status));

        }
        const parsed = new DOMParser().parseFromString(
            await response.text(),
            "text/html"
        );
        host.replaceChildren(...parsed.body.childNodes);

    } catch {

        host.replaceChildren(cell(
            "p",
            "The API reference is unavailable right now.",
            "notice"
        ));
        return;

    }
    mountCode(host);
    index(
        root,
        host
    );
    search(
        root,
        host
    );
    reveal(host);

}
