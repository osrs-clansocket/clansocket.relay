import { markCurrent } from "../builders/element.builder.ts";
import { firstsFor, mountsFor } from "../../runtime/registries/tab.registry.ts";
import { asked, shown, tabs, views } from "../../runtime/resolvers/tab.resolver.ts";

const opened = new Set<string>();

const reveal = function reveal(name: string, view: HTMLElement): void {
    if (shown() !== null && shown() !== view) {
        window.scrollTo({ behavior: "instant", top: 0 });
    }
    markCurrent(tabs(), (tab) => tab instanceof HTMLElement && tab.dataset["tab"] === name, "page");
    for (const section of views()) {
        section.toggleAttribute("data-shown", section === view);
    }
    document.getElementById("panel")?.setAttribute("data-live", "");
};

const run = function run(name: string, view: HTMLElement): void {
    if (!opened.has(name)) {
        opened.add(name);
        for (const mount of firstsFor(name)) {
            void mount(view);
        }
    }
    for (const mount of mountsFor(name)) {
        void mount(view);
    }
};

const show = function show(): void {
    const name = asked() ?? shown()?.dataset["view"] ?? "";
    const view = views().find((section) => section.dataset["view"] === name);
    if (view !== undefined) {
        reveal(name, view);
        run(name, view);
    }
};

export const start = function start(): void {
    window.addEventListener("hashchange", show);
    show();
};
