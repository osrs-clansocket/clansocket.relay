import {cell, emptyRow} from "./dom.ts";
import {field, getJSON, listOf, stringOf} from "./json.ts";

interface Stream {
    readonly "group": string;
    readonly "name": string;
    readonly "sends": string;
    readonly "events": readonly string[];
}

const ALL = "All";

function streamOf (value: unknown): Stream {

    return {
        "group": stringOf(field(
            value,
            "group"
        )),
        "name": stringOf(field(
            value,
            "name"
        )),
        "sends": stringOf(field(
            value,
            "sends"
        )),
        "events": listOf(field(
            value,
            "events"
        )).map(stringOf)
    };

}

function eventsCell (events: readonly string[]): HTMLTableCellElement {

    const data = document.createElement("td");
    for (const [
        i,
        event
    ] of events.entries()) {

        if (i > 0) {

            data.append(", ");

        }
        const link = document.createElement("a");
        link.href = `#api?event=${encodeURIComponent(event)}`;
        link.append(cell(
            "code",
            event
        ));
        data.append(link);

    }
    return data;

}

function row (stream: Stream, withGroup: boolean): HTMLTableRowElement {

    const tr = document.createElement("tr");
    tr.append(cell(
        "td",
        stream.name
    ));
    if (withGroup) {

        tr.append(cell(
            "td",
            stream.group
        ));

    }
    tr.append(
        cell(
            "td",
            stream.sends
        ),
        eventsCell(stream.events)
    );
    return tr;

}

function matches (stream: Stream, text: string, group: string): boolean {

    if (group !== ALL && stream.group !== group) {

        return false;

    }
    const needle = text.trim().toLowerCase();
    return needle === "" || [
        stream.name,
        stream.group,
        stream.sends,
        ...stream.events
    ].some((part) => part.toLowerCase().includes(needle));

}

function chip (label: string, onPick: () => void): HTMLButtonElement {

    const button = document.createElement("button");
    button.type = "button";
    button.className = "filter__chip";
    button.textContent = label;
    button.dataset["group"] = label;
    button.addEventListener(
        "click",
        onPick
    );
    return button;

}

function mountFilter (root: HTMLElement, streams: readonly Stream[]): void {

    const body = root.querySelector<HTMLElement>("[data-streams=\"switches\"]");
    const input = root.querySelector<HTMLInputElement>("[data-streams-filter]");
    const chips = root.querySelector<HTMLElement>("[data-streams-groups]");
    const count = root.querySelector<HTMLElement>("[data-streams-count]");
    if (body === null || input === null || chips === null) {

        return;

    }
    let group = ALL;
    const render = (): void => {

        const shown = streams.filter((stream) => matches(
            stream,
            input.value,
            group
        ));
        body.replaceChildren(...shown.length > 0
            ? shown.map((stream) => row(
                stream,
                true
            ))
            : [
                emptyRow(
                    "No stream matches.",
                    4
                )
            ]);
        for (const button of chips.querySelectorAll<HTMLButtonElement>(".filter__chip")) {

            button.setAttribute(
                "aria-pressed",
                String(button.dataset["group"] === group)
            );

        }
        if (count !== null) {

            count.textContent = `${String(shown.length)} of ${String(streams.length)} streams`;

        }

    };
    const groups = [
        ALL,
        ...new Set(streams.map((stream) => stream.group))
    ];
    chips.replaceChildren(...groups.map((name) => chip(
        name,
        () => {

            group = name;
            render();

        }
    )));
    input.addEventListener(
        "input",
        render
    );
    render();

}

export async function mountStreams (root: HTMLElement): Promise<void> {

    const always = root.querySelector<HTMLElement>("[data-streams=\"always\"]");
    if (always === null) {

        return;

    }
    try {

        const data = await getJSON("/assets/streams.json");
        always.replaceChildren(...listOf(field(
            data,
            "always"
        )).map((value) => row(
            streamOf(value),
            false
        )));
        mountFilter(
            root,
            listOf(field(
                data,
                "streams"
            )).map(streamOf)
        );

    } catch {

        always.replaceChildren(emptyRow(
            "The stream list is unavailable right now.",
            3
        ));

    }

}
