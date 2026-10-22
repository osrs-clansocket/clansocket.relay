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
