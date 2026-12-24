export const encode = function encode(bytes: Uint8Array): string {
    let binary = "";
    for (const byte of bytes) {
        binary += String.fromCodePoint(byte);
    }
    let text = btoa(binary).replaceAll("+", "-").replaceAll("/", "_");
    while (text.endsWith("=")) {
        text = text.slice(0, -1);
    }
    return text;
};

const BASE64_QUANTUM = 4;

export const decode = function decode(text: string): Uint8Array<ArrayBuffer> {
    const base64 = text.trim().replaceAll("-", "+").replaceAll("_", "/");
    const padding = (BASE64_QUANTUM - (base64.length % BASE64_QUANTUM)) % BASE64_QUANTUM;
    const binary = atob(base64 + "=".repeat(padding));
    const bytes = new Uint8Array(binary.length);
    for (let i = 0; i < binary.length; i += 1) {
        bytes[i] = binary.codePointAt(i) ?? 0;
    }
    return bytes;
};

export const utf8 = function utf8(text: string): Uint8Array<ArrayBuffer> {
    const encoded = new TextEncoder().encode(text);
    const bytes = new Uint8Array(encoded.length);
    bytes.set(encoded);
    return bytes;
};
