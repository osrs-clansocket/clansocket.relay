export type Mount = (root: HTMLElement) => Promise<void> | void;

const DEFAULT_TAB = "overview";
const EVERY_TAB = "*";
const mounts = new Map<string, Mount[]>();
const cache = new Map<string, string>();

export const onMount = function onMount(tab: string, mount: Mount): void {
    const list = mounts.get(tab) ?? [];
    list.push(mount);
    mounts.set(tab, list);
};

const tabs = function tabs(): HTMLElement[] {
    return [...document.querySelectorAll<HTMLElement>("[data-tab]")];
};

export const hashParam = function hashParam(key: string): string | null {
    const [, query = ""] = location.hash.slice(1).split("?");
    return new URLSearchParams(query).get(key);
};

const current = function current(): string {
    const [name = ""] = location.hash.slice(1).split("?");
    return tabs().some((tab) => tab.dataset["tab"] === name) ? name : DEFAULT_TAB;
};

const panel = async function panel(name: string): Promise<NodeListOf<ChildNode>> {
    let html = cache.get(name);
    if (html === undefined) {
        const response = await fetch(`/assets/panels/${name}.html`);
        if (!response.ok) {
            throw new Error(`${name}: ${String(response.status)}`);
        }
        html = await response.text();
        cache.set(name, html);
    }
    return new DOMParser().parseFromString(html, "text/html").body.childNodes;
};

const show = async function show(): Promise<void> {
    const name = current();
    const host = document.getElementById("panel");
    if (host === null) {
        return;
    }
    for (const tab of tabs()) {
        if (tab.dataset["tab"] === name) {
            tab.setAttribute("aria-current", "page");
        } else {
            tab.removeAttribute("aria-current");
        }
    }
    try {
        host.replaceChildren(...(await panel(name)));
    } catch {
        const note = document.createElement("p");
        note.className = "notice";
        note.textContent = "This section is unavailable right now.";
        host.replaceChildren(note);
        return;
    }
    host.dataset["tab"] = name;
    for (const mount of [...(mounts.get(name) ?? []), ...(mounts.get(EVERY_TAB) ?? [])]) {
        void mount(host);
    }
};

export const start = async function start(): Promise<void> {
    window.addEventListener("hashchange", () => {
        void show();
    });
    return show();
};
