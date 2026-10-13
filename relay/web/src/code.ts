const LANGUAGES: Readonly<Record<string, string>> = {
    "shell": "Shell",
    "node": "Node.js",
    "python": "Python",
    "go": "Go",
    "json": "Response",
    "text": "Text"
};

const HASH_COMMENTS = new Set([
    "shell",
    "python"
]);
const KEYWORDS = new Set([
    "async",
    "await",
    "break",
    "case",
    "const",
    "def",
    "defer",
    "elif",
    "else",
    "for",
    "from",
    "func",
    "if",
    "import",
    "in",
    "let",
    "nil",
    "null",
    "raise",
    "return",
    "struct",
    "switch",
    "throw",
    "true",
    "false",
    "type",
    "var",
    "with",
    "new",
    "None",
    "True",
    "False"
]);
const COPIED_MS = 1500;

let preferred = "node";

function languageOf (pre: HTMLElement): string {

    return pre.dataset["lang"] ?? "text";

}

function tokenPattern (language: string): RegExp {

    const comment = HASH_COMMENTS.has(language)
        ? "#[^\\n]*"
        : "\\/\\/[^\\n]*";
    return new RegExp(
        `(${comment})|("(?:[^"\\\\\\n]|\\\\.)*"|'[^'\\n]*'|\`[^\`]*\`)|(\\b\\d+(?:\\.\\d+)?\\b)|(\\b[A-Za-z_]+\\b)`,
        "g"
    );

}

function token (text: string, kind: string): HTMLSpanElement {

    const span = document.createElement("span");
    span.className = `tok tok--${kind}`;
    span.textContent = text;
    return span;

}

function highlightText (node: Text, pattern: RegExp): void {

    const text = node.data;
    const parts: Node[] = [];
    let last = 0;
    for (const match of text.matchAll(pattern)) {

        const [
            whole,
            comment,
            string,
            num,
            word
        ] = match;
        const start = match.index;
        let kind = "";
        if (comment !== undefined) {

            kind = "comment";

        } else if (string !== undefined) {

            kind = "string";

        } else if (num !== undefined) {

            kind = "number";

        } else if (word !== undefined && KEYWORDS.has(word)) {

            kind = "keyword";

        }
        if (kind === "") {

            continue;

        }
        parts.push(
            document.createTextNode(text.slice(
                last,
                start
            )),
            token(
                whole,
                kind
            )
        );
        last = start + whole.length;

    }
    if (parts.length === 0) {

        return;

    }
    parts.push(document.createTextNode(text.slice(last)));
    node.replaceWith(...parts);

}

function highlight (pre: HTMLElement): void {

    const code = pre.querySelector("code");
    if (code === null || code.dataset["lit"] === "1") {

        return;

    }
    code.dataset["lit"] = "1";
    const pattern = tokenPattern(languageOf(pre));
    const texts = [...code.childNodes].filter((node): node is Text => node.nodeType === Node.TEXT_NODE);
    for (const text of texts) {

        highlightText(
            text,
            pattern
        );

    }

}

function copyButton (source: HTMLElement, label = "Copy"): HTMLButtonElement {

    const button = document.createElement("button");
    button.type = "button";
    button.className = "code__copy";
    button.textContent = "Copy";
    button.setAttribute(
        "aria-label",
        label
    );
    button.addEventListener(
        "click",
        () => {

            const text = (source.querySelector("code") ?? source).textContent ?? "";
            void navigator.clipboard.writeText(text).then(
                () => {

                    button.textContent = "Copied";
                    button.dataset["state"] = "done";

                },
                () => {

                    button.textContent = "Copy failed";
                    button.dataset["state"] = "failed";

                }
            );
            window.setTimeout(
                () => {

                    button.textContent = "Copy";
                    delete button.dataset["state"];

                },
                COPIED_MS
            );

        }
    );
    return button;

}

function decorate (pre: HTMLElement): void {

    if (pre.querySelector(".code__copy") !== null) {

        return;

    }
    highlight(pre);
    pre.classList.add("code__block");
    pre.tabIndex = 0;
    pre.prepend(copyButton(pre));

}

function select (root: ParentNode, language: string): void {

    for (const group of root.querySelectorAll<HTMLElement>("[data-code]")) {

        const blocks = [...group.querySelectorAll<HTMLElement>(":scope > pre")];
        const chosen = blocks.some((pre) => languageOf(pre) === language)
            ? language
            : languageOf(blocks[0] ?? group);
        for (const pre of blocks) {

            pre.hidden = languageOf(pre) !== chosen;

        }
        for (const tab of group.querySelectorAll<HTMLButtonElement>("[role=tab]")) {

            const on = tab.dataset["lang"] === chosen;
            tab.setAttribute(
                "aria-selected",
                String(on)
            );
            tab.tabIndex = on
                ? 0
                : -1;

        }

    }

}

function tablist (root: ParentNode, group: HTMLElement): HTMLElement {

    const list = document.createElement("div");
    list.className = "code__tabs";
    list.setAttribute(
        "role",
        "tablist"
    );
    list.setAttribute(
        "aria-label",
        "Language"
    );
    for (const pre of group.querySelectorAll<HTMLElement>(":scope > pre")) {

        const language = languageOf(pre);
        const tab = document.createElement("button");
        tab.type = "button";
        tab.className = "code__tab";
        tab.setAttribute(
            "role",
            "tab"
        );
        tab.dataset["lang"] = language;
        tab.textContent = LANGUAGES[language] ?? language;
        tab.addEventListener(
            "click",
            () => {

                if (language !== "json" && language !== "text") {

                    preferred = language;

                }
                select(
                    root,
                    language
                );

            }
        );
        list.append(tab);

    }
    list.addEventListener(
        "keydown",
        (event) => {

            if (event.key !== "ArrowRight" && event.key !== "ArrowLeft") {

                return;

            }
            const tabs = [...list.querySelectorAll<HTMLButtonElement>("[role=tab]")];
            const at = tabs.findIndex((tab) => tab.getAttribute("aria-selected") === "true");
            const next = tabs[(at + (event.key === "ArrowRight"
                ? 1
                : tabs.length - 1)) % tabs.length];
            next?.click();
            next?.focus();

        }
    );
    return list;

}

export function fill (root: ParentNode, name: string, value: string): void {

    for (const slot of root.querySelectorAll<HTMLElement>(`[data-fill="${name}"]`)) {

        slot.textContent = value;
        slot.classList.add("fill--set");

    }

}

export function mountCode (root: HTMLElement): void {

    for (const group of root.querySelectorAll<HTMLElement>("[data-code]")) {

        if (group.querySelector(".code__tabs") === null) {

            group.prepend(tablist(
                root,
                group
            ));

        }

    }
    for (const pre of root.querySelectorAll<HTMLElement>("pre[data-lang]")) {

        decorate(pre);

    }
    for (const value of root.querySelectorAll<HTMLElement>("[data-copy]")) {

        if (!(value.nextElementSibling?.classList.contains("code__copy") ?? false)) {

            const button = copyButton(
                value,
                `Copy the ${value.dataset["copy"] ?? "value"}`
            );
            button.classList.add("code__copy--inline");
            value.after(button);

        }

    }
    select(
        root,
        preferred
    );

}
