import { getJSON, getText } from "../adapters/http.adapter.ts";

const cache = new Map<string, string>();
let spec: Promise<unknown> | null = null;

export const protocol = async function protocol(): Promise<unknown> {
    spec ??= getJSON("/assets/protocol.generated.json").catch(() => null);
    return spec;
};

export const panel = async function panel(file: string): Promise<NodeListOf<ChildNode>> {
    let html = cache.get(file);
    if (html === undefined) {
        html = await getText(`/assets/${file}`);
        cache.set(file, html);
    }
    return new DOMParser().parseFromString(html, "text/html").body.childNodes;
};
