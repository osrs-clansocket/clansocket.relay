import { lexemes } from "../../core/lexers/code.lexer.ts";
import { button } from "../builders/element.builder.ts";

const LANGUAGES: Readonly<Record<string, string>> = {
    go: "Go",
    json: "Response",
    node: "Node.js",
    python: "Python",
    shell: "Shell",
    text: "Text",
};

const COPIED_MS = 1500;

let preferred = "node";

const languageOf = function languageOf(pre: HTMLElement): string {
    return pre.dataset["lang"] ?? "text";
};

const token = function token(text: string, kind: string): HTMLSpanElement {
    const span = document.createElement("span");
    span.className = `tok tok--${kind}`;
    span.textContent = text;
    return span;
};

const highlightText = function highlightText(node: Text, language: string): void {
    const text = node.data;
    const parts: Node[] = [];
    let last = 0;
    for (const lexeme of lexemes(text, language)) {
        if (lexeme.kind === "") {
            continue;
        }
        parts.push(
            document.createTextNode(text.slice(last, lexeme.start)),
            token(text.slice(lexeme.start, lexeme.end), lexeme.kind),
        );
        last = lexeme.end;
    }
    if (parts.length === 0) {
        return;
    }
    parts.push(document.createTextNode(text.slice(last)));
    node.replaceWith(...parts);
};

const highlight = function highlight(pre: HTMLElement): void {
    const code = pre.querySelector("code");
    if (code === null || code.dataset["lit"] === "1") {
        return;
    }
    code.dataset["lit"] = "1";
    const language = languageOf(pre);
    const texts = [...code.childNodes].filter((node): node is Text => node.nodeType === Node.TEXT_NODE);
    for (const text of texts) {
        highlightText(text, language);
    }
};

const copyButton = function copyButton(source: HTMLElement, label = "Copy"): HTMLButtonElement {
    const copy = button("Copy", "code__copy");
    copy.setAttribute("aria-label", label);
    copy.addEventListener("click", () => {
        const text = (source.querySelector("code") ?? source).textContent ?? "";
        void navigator.clipboard.writeText(text).then(
            () => {
                copy.textContent = "Copied";
                copy.dataset["state"] = "done";
            },
            () => {
                copy.textContent = "Copy failed";
                copy.dataset["state"] = "failed";
            },
        );
        window.setTimeout(() => {
            copy.textContent = "Copy";
            delete copy.dataset["state"];
        }, COPIED_MS);
    });
    return copy;
};

const decorate = function decorate(pre: HTMLElement): void {
    if (pre.querySelector(".code__copy") !== null) {
        return;
    }
    highlight(pre);
    pre.classList.add("code__block");
    pre.tabIndex = 0;
    pre.prepend(copyButton(pre));
};

const select = function select(root: ParentNode, language: string): void {
    for (const group of root.querySelectorAll<HTMLElement>("[data-code]")) {
        const blocks = [...group.querySelectorAll<HTMLElement>(":scope > pre")];
        const chosen = blocks.some((pre) => languageOf(pre) === language) ? language : languageOf(blocks[0] ?? group);
        for (const pre of blocks) {
            pre.hidden = languageOf(pre) !== chosen;
        }
        for (const tab of group.querySelectorAll<HTMLButtonElement>("[role=tab]")) {
            const on = tab.dataset["lang"] === chosen;
            tab.setAttribute("aria-selected", String(on));
            tab.tabIndex = on ? 0 : -1;
        }
    }
};

const languageTab = function languageTab(root: ParentNode, language: string): HTMLButtonElement {
    const tab = button(LANGUAGES[language] ?? language, "code__tab");
    tab.setAttribute("role", "tab");
    tab.dataset["lang"] = language;
    tab.addEventListener("click", () => {
        if (language !== "json" && language !== "text") {
            preferred = language;
        }
        select(root, language);
    });
    return tab;
};

const stepTabs = function stepTabs(list: HTMLElement, event: KeyboardEvent): void {
    if (event.key !== "ArrowRight" && event.key !== "ArrowLeft") {
        return;
    }
    const tabs = [...list.querySelectorAll<HTMLButtonElement>("[role=tab]")];
    const at = tabs.findIndex((tab) => tab.getAttribute("aria-selected") === "true");
    const next = tabs[(at + (event.key === "ArrowRight" ? 1 : tabs.length - 1)) % tabs.length];
    next?.click();
    next?.focus();
};

const tablist = function tablist(root: ParentNode, group: HTMLElement): HTMLElement {
    const list = document.createElement("div");
    list.className = "code__tabs";
    list.setAttribute("role", "tablist");
    list.setAttribute("aria-label", "Language");
    for (const pre of group.querySelectorAll<HTMLElement>(":scope > pre")) {
        list.append(languageTab(root, languageOf(pre)));
    }
    list.addEventListener("keydown", (event) => {
        stepTabs(list, event);
    });
    return list;
};

export const fill = function fill(root: ParentNode, name: string, value: string): void {
    for (const slot of root.querySelectorAll<HTMLElement>(`[data-fill="${name}"]`)) {
        slot.textContent = value;
        slot.classList.add("fill--set");
    }
};

export const mountCode = function mountCode(root: HTMLElement): void {
    for (const group of root.querySelectorAll<HTMLElement>("[data-code]")) {
        if (group.querySelector(".code__tabs") === null) {
            group.prepend(tablist(root, group));
        }
    }
    for (const pre of root.querySelectorAll<HTMLElement>("pre[data-lang]")) {
        decorate(pre);
    }
    for (const value of root.querySelectorAll<HTMLElement>("[data-copy]")) {
        if (!(value.nextElementSibling?.classList.contains("code__copy") ?? false)) {
            const copy = copyButton(value, `Copy the ${value.dataset["copy"] ?? "value"}`);
            copy.classList.add("code__copy--inline");
            value.after(copy);
        }
    }
    select(root, preferred);
};
