export const cell = function cell<K extends keyof HTMLElementTagNameMap>(
    tag: K,
    text: string,
    className?: string,
): HTMLElementTagNameMap[K] {
    const element = document.createElement(tag);
    element.textContent = text;
    if (className !== undefined) {
        element.className = className;
    }
    return element;
};

export const button = function button(text: string, className: string): HTMLButtonElement {
    const element = cell("button", text, className);
    element.type = "button";
    return element;
};

export const markCurrent = function markCurrent(
    elements: Iterable<Element>,
    isCurrent: (element: Element, index: number) => boolean,
    value: string,
): void {
    let index = 0;
    for (const element of elements) {
        if (isCurrent(element, index)) {
            element.setAttribute("aria-current", value);
        } else {
            element.removeAttribute("aria-current");
        }
        index += 1;
    }
};

export const emptyRow = function emptyRow(text: string, span: number): HTMLTableRowElement {
    const row = document.createElement("tr");
    const data = cell("td", text, "empty");
    data.colSpan = span;
    row.append(data);
    return row;
};

export const setAll = function setAll(root: ParentNode, selector: string, text: string): void {
    for (const element of root.querySelectorAll(selector)) {
        element.textContent = text;
    }
};
