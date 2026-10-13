import {field, getJSON, listOf, stringOf} from "./json.ts";
import {STATS_EVENT} from "./live.ts";

let meanings: Promise<ReadonlyMap<string, string>> | null = null;

function load (): Promise<ReadonlyMap<string, string>> {

    meanings ??= getJSON("/assets/contract.generated.json").then(
        (spec) => new Map(listOf(field(
            spec,
            "stats"
        )).map((entry) => [
            stringOf(field(
                entry,
                "field"
            )),
            stringOf(field(
                entry,
                "meaning"
            ))
        ])),
        () => new Map<string, string>()
    );
    return meanings;

}

function sentence (text: string): string {

    return text === ""
        ? ""
        : `${text.charAt(0).toUpperCase()}${text.slice(1)}.`;

}

function hint (text: string): HTMLSpanElement {

    const span = document.createElement("span");
    span.className = "card__hint";
    span.textContent = sentence(text);
    return span;

}

function hintCards (root: HTMLElement, known: ReadonlyMap<string, string>): void {

    for (const value of root.querySelectorAll<HTMLElement>(".card__value")) {

        const card = value.closest(".card");
        const key = value.dataset["k"] ?? value.querySelector<HTMLElement>("[data-k]")?.dataset["k"] ?? "";
        const text = known.get(key) ?? "";
        if (card !== null && text !== "" && card.querySelector(".card__hint") === null) {

            card.append(hint(text));

        }

    }

}

function hintRows (root: HTMLElement, known: ReadonlyMap<string, string>): void {

    for (const cellWithKey of root.querySelectorAll<HTMLElement>("tr > td[data-k], tr > td > [data-k]")) {

        if (cellWithKey.closest(".facts") !== null) {

            continue;

        }
        const row = cellWithKey.closest("tr");
        const head = row?.querySelector("th");
        const text = known.get(cellWithKey.dataset["k"] ?? "") ?? "";
        if (head !== null && head !== undefined && text !== "" && head.querySelector(".card__hint") === null) {

            head.append(hint(text));

        }

    }

}

function hintTables (root: HTMLElement, known: ReadonlyMap<string, string>): void {

    for (const body of root.querySelectorAll<HTMLElement>("tbody[data-map]")) {

        const heading = body.closest(".card")?.querySelector("h3");
        const text = known.get(body.dataset["map"] ?? "") ?? "";
        if (heading !== null && heading !== undefined && text !== "" && heading.nextElementSibling?.classList.contains("card__hint") !== true) {

            heading.after(hint(text));

        }

    }

}

function hintMapRows (root: ParentNode, known: ReadonlyMap<string, string>): void {

    for (const body of root.querySelectorAll<HTMLElement>("tbody[data-map][data-plain]")) {

        const prefix = body.dataset["map"] ?? "";
        for (const head of body.querySelectorAll<HTMLElement>("tr > th[scope=row]")) {

            const key = head.closest("tr")?.dataset["key"] ?? "";
            const text = known.get(`${prefix}.${key}`) ?? "";
            if (text !== "" && head.querySelector(".card__hint") === null) {

                head.append(hint(text));

            }

        }

    }

}

let watching = false;

export async function mountHints (root: HTMLElement): Promise<void> {

    const known = await load();
    hintCards(
        root,
        known
    );
    hintRows(
        root,
        known
    );
    hintTables(
        root,
        known
    );
    hintMapRows(
        root,
        known
    );
    if (!watching) {

        watching = true;
        document.addEventListener(
            STATS_EVENT,
            () => {

                hintMapRows(
                    document,
                    known
                );

            }
        );

    }

}
