const DEFAULT_TAB = "overview";

export const tabs = function tabs(): HTMLElement[] {
    return [...document.querySelectorAll<HTMLElement>("[data-tab]")];
};

export const hashParam = function hashParam(key: string): string | null {
    const [, query = ""] = location.hash.slice(1).split("?");
    return new URLSearchParams(query).get(key);
};

export const current = function current(): string {
    const [name = ""] = location.hash.slice(1).split("?");
    return tabs().some((tab) => tab.dataset["tab"] === name) ? name : DEFAULT_TAB;
};

export const panelOf = function panelOf(name: string): string {
    return tabs().find((tab) => tab.dataset["tab"] === name)?.dataset["panel"] ?? name;
};
