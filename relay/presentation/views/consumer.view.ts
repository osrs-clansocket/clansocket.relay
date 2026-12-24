import { field, listOf, stringOf } from "../../core/readers/json.reader.ts";
import { getJSON } from "../../runtime/adapters/http.adapter.ts";
import { cell } from "../builders/element.builder.ts";

const consumerCard = function consumerCard(consumer: unknown): HTMLElement {
    const card = document.createElement("div");
    card.className = "card";
    const link = document.createElement("a");
    link.href = stringOf(field(consumer, "url"));
    link.textContent = stringOf(field(consumer, "name"));
    const heading = document.createElement("h3");
    heading.append(link);
    card.append(heading, cell("p", stringOf(field(consumer, "summary"))));
    return card;
};

export const mountDirectory = async function mountDirectory(root: HTMLElement): Promise<void> {
    const host = root.querySelector<HTMLElement>("[data-consumers]");
    if (host === null) {
        return;
    }
    try {
        const directory = await getJSON("/assets/consumer.asset.json");
        host.replaceChildren(...listOf(field(directory, "consumers")).map(consumerCard));
    } catch {
        host.replaceChildren(cell("p", "The consumer directory is unavailable right now.", "notice"));
    }
};
