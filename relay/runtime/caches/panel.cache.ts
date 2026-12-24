import { getText } from "../adapters/http.adapter.ts";

const cache = new Map<string, string>();

export const panel = async function panel(name: string): Promise<NodeListOf<ChildNode>> {
    let html = cache.get(name);
    if (html === undefined) {
        html = await getText(`/assets/${name}.asset.html`);
        cache.set(name, html);
    }
    return new DOMParser().parseFromString(html, "text/html").body.childNodes;
};
