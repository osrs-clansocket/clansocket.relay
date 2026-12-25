import { markCurrent } from "../builders/element.builder.ts";
import { panel } from "../../runtime/caches/panel.cache.ts";
import { mountsFor } from "../../runtime/registries/tab.registry.ts";
import { current, panelOf, tabs } from "../../runtime/resolvers/tab.resolver.ts";

const show = async function show(): Promise<void> {
    const name = current();
    const host = document.getElementById("panel");
    if (host === null) {
        return;
    }
    markCurrent(tabs(), (tab) => tab instanceof HTMLElement && tab.dataset["tab"] === name, "page");
    try {
        host.replaceChildren(...(await panel(`${panelOf(name)}.asset.html`)));
    } catch {
        const note = document.createElement("p");
        note.className = "notice";
        note.textContent = "This section is unavailable right now.";
        host.replaceChildren(note);
        return;
    }
    host.dataset["tab"] = name;
    for (const mount of mountsFor(name)) {
        void mount(host);
    }
};

export const start = async function start(): Promise<void> {
    window.addEventListener("hashchange", () => {
        void show();
    });
    return show();
};
