const DEFAULT_TAB = "overview";

const parts = function parts(): [string, string] {
    const [name = "", query = ""] = location.hash.slice(1).split("?");
    return [name, query];
};

export const tabs = function tabs(): HTMLElement[] {
    return [...document.querySelectorAll<HTMLElement>("[data-tab]")];
};

export const views = function views(): HTMLElement[] {
    return [...document.querySelectorAll<HTMLElement>("[data-view]")];
};

export const shown = function shown(): HTMLElement | null {
    return document.querySelector<HTMLElement>("[data-shown]");
};

export const hashParam = function hashParam(key: string): string | null {
    const [, query] = parts();
    return new URLSearchParams(query).get(key);
};

export const hashTail = function hashTail(prefix: string): string | null {
    const [name] = parts();
    return name.startsWith(prefix) ? name.slice(prefix.length) : null;
};

export const asked = function asked(): string | null {
    const [name] = parts();
    const place = name === "" ? null : document.getElementById(name);
    if (place === null) {
        return DEFAULT_TAB;
    }
    const view = place.closest<HTMLElement>("[data-view]");
    return view?.dataset["view"] ?? (shown() === null ? DEFAULT_TAB : null);
};
