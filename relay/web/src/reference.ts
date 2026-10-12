import { cell } from "./dom.ts";

export async function mountReference(root: HTMLElement): Promise<void> {
    const host = root.querySelector<HTMLElement>("[data-contract]");
    if (host === null) {
        return;
    }
    try {
        const response = await fetch("/assets/contract.generated.html");
        if (!response.ok) {
            throw new Error(String(response.status));
        }
        const parsed = new DOMParser().parseFromString(await response.text(), "text/html");
        host.replaceChildren(...parsed.body.childNodes);
    } catch {
        host.replaceChildren(cell("p", "The API reference is unavailable right now.", "notice"));
    }
}
