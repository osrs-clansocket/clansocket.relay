import { getJSON, getText } from "../adapters/http.adapter.ts";

const REFERENCE = "/assets/protocol.generated.html";

let spec: Promise<unknown> | null = null;

export const protocol = async function protocol(): Promise<unknown> {
    spec ??= getJSON("/assets/protocol.generated.json").catch(() => null);
    return spec;
};

export const reference = async function reference(): Promise<Element[]> {
    const page = new DOMParser().parseFromString(await getText(REFERENCE), "text/html");
    return [...page.querySelectorAll("main > :not(h1, .lead)")];
};
