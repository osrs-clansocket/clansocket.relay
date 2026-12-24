export interface Lexeme {
    readonly start: number;
    readonly end: number;
    readonly kind: string;
}

const HASH_COMMENTS = new Set(["shell", "python"]);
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
    "False",
]);
const NEWLINE = "\n";
const BACKSLASH = "\\";
const DIGITS = "0123456789";
const LETTERS = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz_";

const isDigit = function isDigit(character: string): boolean {
    return character !== "" && DIGITS.includes(character);
};

const isLetter = function isLetter(character: string): boolean {
    return character !== "" && LETTERS.includes(character);
};

const isWordCharacter = function isWordCharacter(character: string): boolean {
    return isLetter(character) || isDigit(character);
};

const lineEnd = function lineEnd(text: string, from: number): number {
    const end = text.indexOf(NEWLINE, from);
    return end === -1 ? text.length : end;
};

const commentAt = function commentAt(text: string, at: number, hashed: boolean): number {
    const opener = hashed ? "#" : "//";
    return text.startsWith(opener, at) ? lineEnd(text, at) : -1;
};

const templateEnd = function templateEnd(text: string, at: number): number {
    const close = text.indexOf("`", at + 1);
    return close === -1 ? -1 : close + 1;
};

const singleEnd = function singleEnd(text: string, at: number): number {
    const close = text.indexOf("'", at + 1);
    return close === -1 || close > lineEnd(text, at) ? -1 : close + 1;
};

const escapedStep = function escapedStep(text: string, cursor: number): number {
    const next = text.charAt(cursor + 1);
    return next === "" || next === NEWLINE ? -1 : 2;
};

const doubleEnd = function doubleEnd(text: string, at: number): number {
    let cursor = at + 1;
    while (cursor < text.length) {
        const character = text.charAt(cursor);
        if (character === '"') {
            return cursor + 1;
        }
        if (character === NEWLINE) {
            return -1;
        }
        const step = character === BACKSLASH ? escapedStep(text, cursor) : 1;
        if (step === -1) {
            return -1;
        }
        cursor += step;
    }
    return -1;
};

const QUOTES: Readonly<Record<string, (text: string, at: number) => number>> = {
    "`": templateEnd,
    "'": singleEnd,
    '"': doubleEnd,
};

const quotedAt = function quotedAt(text: string, at: number): number {
    const end = QUOTES[text.charAt(at)];
    return end === undefined ? -1 : end(text, at);
};

const digitsFrom = function digitsFrom(text: string, from: number): number {
    let cursor = from;
    while (isDigit(text.charAt(cursor))) {
        cursor += 1;
    }
    return cursor;
};

const numberAt = function numberAt(text: string, at: number): number {
    if (!isDigit(text.charAt(at)) || isWordCharacter(text.charAt(at - 1))) {
        return -1;
    }
    const whole = digitsFrom(text, at);
    if (text.charAt(whole) === "." && isDigit(text.charAt(whole + 1))) {
        const fraction = digitsFrom(text, whole + 1);
        if (!isWordCharacter(text.charAt(fraction))) {
            return fraction;
        }
    }
    return isWordCharacter(text.charAt(whole)) ? -1 : whole;
};

const wordAt = function wordAt(text: string, at: number): number {
    if (!isLetter(text.charAt(at)) || isWordCharacter(text.charAt(at - 1))) {
        return -1;
    }
    let cursor = at;
    while (isLetter(text.charAt(cursor))) {
        cursor += 1;
    }
    return isWordCharacter(text.charAt(cursor)) ? -1 : cursor;
};

const lexemeAt = function lexemeAt(text: string, at: number, hashed: boolean): Lexeme | null {
    const comment = commentAt(text, at, hashed);
    if (comment !== -1) {
        return { start: at, end: comment, kind: "comment" };
    }
    const quoted = quotedAt(text, at);
    if (quoted !== -1) {
        return { start: at, end: quoted, kind: "string" };
    }
    const number = numberAt(text, at);
    if (number !== -1) {
        return { start: at, end: number, kind: "number" };
    }
    const word = wordAt(text, at);
    if (word === -1) {
        return null;
    }
    return { start: at, end: word, kind: KEYWORDS.has(text.slice(at, word)) ? "keyword" : "" };
};

export const lexemes = function lexemes(text: string, language: string): Lexeme[] {
    const hashed = HASH_COMMENTS.has(language);
    const found: Lexeme[] = [];
    let at = 0;
    while (at < text.length) {
        const lexeme = lexemeAt(text, at, hashed);
        if (lexeme !== null) {
            found.push(lexeme);
        }
        at = Math.max(lexeme?.end ?? at + 1, at + 1);
    }
    return found;
};
