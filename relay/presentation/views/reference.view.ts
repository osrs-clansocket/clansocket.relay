import { button, cell } from "../builders/element.builder.ts";
import { reference } from "../../runtime/caches/panel.cache.ts";
import { hashParam } from "../../runtime/resolvers/tab.resolver.ts";
import { mountCode } from "./code.view.ts";

const index = function index(root: HTMLElement, host: HTMLElement): void {
    const list = root.querySelector("[data-api-index]");
    if (list === null) {
        return;
    }
    list.replaceChildren(
        ...[...host.querySelectorAll<HTMLElement>("h3[data-index]")].map((heading) => {
            const item = document.createElement("li");
            const link = button(heading.textContent, "api__link");
            link.addEventListener("click", () => {
                heading.scrollIntoView({ block: "start" });
            });
            item.append(link);
            return item;
        }),
    );
};

const search = function search(root: HTMLElement, host: HTMLElement): void {
    const input = root.querySelector<HTMLInputElement>("[data-api-search]");
    const count = root.querySelector<HTMLElement>("[data-api-count]");
    if (input === null) {
        return;
    }
    const entries = [...host.querySelectorAll<HTMLDetailsElement>("[data-search]")];
    input.addEventListener("input", () => {
        const needle = input.value.trim().toLowerCase();
        let shown = 0;
        for (const entry of entries) {
            const hit = needle === "" || (entry.textContent ?? "").toLowerCase().includes(needle);
            entry.hidden = !hit;
            entry.open = hit && needle.length > 2;
            shown += hit ? 1 : 0;
        }
        if (count !== null) {
            count.textContent = needle === "" ? "" : `${String(shown)} of ${String(entries.length)} routes and events`;
        }
    });
};

export const revealEvent = function revealEvent(root: HTMLElement): void {
    const event = hashParam("event");
    if (event === null) {
        return;
    }
    const target = root.querySelector<HTMLDetailsElement>(`#event-${CSS.escape(event)}`);
    if (target !== null) {
        target.open = true;
        window.requestAnimationFrame(() => {
            target.scrollIntoView({ block: "start" });
        });
    }
};

export const mountReference = async function mountReference(root: HTMLElement): Promise<void> {
    const host = root.querySelector<HTMLElement>("[data-contract]");
    if (host === null) {
        return;
    }
    try {
        host.replaceChildren(...(await reference()));
    } catch {
        host.replaceChildren(cell("p", "The API reference is unavailable right now.", "notice"));
        return;
    }
    mountCode(host);
    index(root, host);
    search(root, host);
    revealEvent(root);
};
