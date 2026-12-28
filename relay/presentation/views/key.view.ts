import { dateTime, duration } from "../../core/formatters/figure.formatter.ts";
import { pick, stringOf } from "../../core/readers/json.reader.ts";
import { getJSON } from "../../runtime/adapters/http.adapter.ts";
import { fill } from "./code.view.ts";
import { decode, encode, utf8 } from "../../core/converters/encoding.converter.ts";

const ED25519 = { name: "Ed25519" } as const;
const SEED_BYTES = 32;
const GRANT_FIELDS = 4;
const MS_PER_SECOND = 1000;

let testKey: CryptoKey | null = null;
let testPublic = "";
let testSeed = "";

export const showTestKey = function showTestKey(root: ParentNode): void {
    if (testPublic === "") {
        return;
    }
    fill(root, "consumerKey", testPublic);
    fill(root, "privateSeed", testSeed);
    const out = root.querySelector<HTMLElement>("[data-keygen-out]");
    if (out !== null) {
        out.hidden = false;
    }
};

const verifyWith = async function verifyWith(
    publicKey: string,
    message: Uint8Array<ArrayBuffer>,
    signature: string,
): Promise<boolean> {
    const key = await crypto.subtle.importKey("raw", decode(publicKey), ED25519, false, ["verify"]);
    return crypto.subtle.verify(ED25519, key, decode(signature), message);
};

const row = function row(list: HTMLElement, term: string, value: string, className?: string): void {
    const dt = document.createElement("dt");
    dt.textContent = term;
    const dd = document.createElement("dd");
    dd.textContent = value;
    if (className !== undefined) {
        dd.className = className;
    }
    list.append(dt, dd);
};

const note = function note(element: HTMLElement | null, text: string, mark = ""): void {
    if (element !== null) {
        element.textContent = text;
        element.hidden = false;
        element.classList.toggle("good", mark === "good");
        element.classList.toggle("bad", mark === "bad");
    }
};

const isUnable = function isUnable(error: unknown): boolean {
    return error instanceof DOMException && error.name === "NotSupportedError";
};

const makeKey = async function makeKey(root: HTMLElement): Promise<void> {
    const out = root.querySelector<HTMLElement>("[data-keygen-out]");
    const status = root.querySelector<HTMLElement>("[data-keygen-note]");
    try {
        const pair = await crypto.subtle.generateKey(ED25519, true, ["sign", "verify"]);
        if (!("privateKey" in pair)) {
            throw new Error("no key pair");
        }
        testKey = pair.privateKey;
        const publicRaw = new Uint8Array(await crypto.subtle.exportKey("raw", pair.publicKey));
        const pkcs8 = new Uint8Array(await crypto.subtle.exportKey("pkcs8", pair.privateKey));
        testPublic = encode(publicRaw);
        testSeed = encode(pkcs8.slice(-SEED_BYTES));
        showTestKey(root);
        if (out !== null) {
            out.hidden = false;
        }
        note(status, "The examples on this page now carry this public key.");
    } catch {
        note(status, "This browser cannot make Ed25519 keys. Use the commands above on your server.");
    }
};

const expiryText = function expiryText(expiresAt: number): string {
    const left = (expiresAt - Date.now()) / MS_PER_SECOND;
    const when = dateTime.format(new Date(expiresAt));
    return left > 0 ? `${when}, in ${duration(left)}` : `${when}, expired`;
};

const grantFields = function grantFields(payloadPart: string): string[] {
    try {
        return new TextDecoder().decode(decode(payloadPart)).split("\n");
    } catch {
        return [];
    }
};

const showGrant = function showGrant(out: HTMLElement, fields: readonly string[]): void {
    const [clan = "", consumerKey = "", issuedAt = "0", expiresAt = "0"] = fields;
    row(out, "Clan", clan);
    row(out, "Consumer key", consumerKey, "key");
    row(out, "Issued", dateTime.format(new Date(Number(issuedAt))));
    row(out, "Expires", expiryText(Number(expiresAt)));
};

const checkGrant = async function checkGrant(
    out: HTMLElement,
    payloadPart: string,
    signaturePart: string,
): Promise<void> {
    const stats = await getJSON("/v1/stats").catch(() => null);
    if (stats === null) {
        row(out, "Signature", "Not checked: the relay gave no answer. Try again.", "bad");
        return;
    }
    try {
        const relayKey = stringOf(pick(stats, "relay.signingKey"));
        const valid = await verifyWith(relayKey, decode(payloadPart), signaturePart);
        row(out, "Signature", valid ? "Signed by this relay" : "Not signed by this relay", valid ? "good" : "bad");
    } catch (error) {
        const reason = isUnable(error) ? "This browser cannot check it" : "Not valid base64url Ed25519 data";
        row(out, "Signature", reason, "bad");
    }
};

const readGrant = async function readGrant(root: HTMLElement): Promise<void> {
    const input = root.querySelector<HTMLTextAreaElement>("[data-grant-input]");
    const out = root.querySelector<HTMLElement>("[data-grant-out]");
    if (input === null || out === null) {
        return;
    }
    out.replaceChildren();
    out.hidden = false;
    const [payloadPart = "", signaturePart = ""] = input.value.trim().split(".");
    const fields = grantFields(payloadPart);
    if (fields.length !== GRANT_FIELDS || signaturePart === "") {
        row(out, "Result", "This is not a grant. A grant is two base64url parts joined by a dot.", "bad");
        return;
    }
    showGrant(out, fields);
    await checkGrant(out, payloadPart, signaturePart);
};

const checkProof = async function checkProof(root: HTMLElement): Promise<void> {
    const value = (name: string): string =>
        root.querySelector<HTMLInputElement>(`[data-proof="${name}"]`)?.value.trim() ?? "";
    const result = root.querySelector<HTMLElement>("[data-proof-result]");
    try {
        const valid = await verifyWith(value("key"), utf8(value("nonce")), value("signature"));
        note(
            result,
            valid
                ? "The signature is valid for this key and nonce."
                : "The signature does not match this key and nonce.",
            valid ? "good" : "bad",
        );
    } catch (error) {
        const reason = isUnable(error)
            ? "This browser cannot check Ed25519 signatures."
            : "The key or the signature is not valid base64url Ed25519 data.";
        note(result, reason, "bad");
    }
};

const signProof = async function signProof(root: HTMLElement): Promise<void> {
    const result = root.querySelector<HTMLElement>("[data-proof-result]");
    const nonce = root.querySelector<HTMLInputElement>('[data-proof="nonce"]');
    const signature = root.querySelector<HTMLInputElement>('[data-proof="signature"]');
    const key = root.querySelector<HTMLInputElement>('[data-proof="key"]');
    if (testKey === null) {
        note(result, "Make a test key in step 2 first.");
        return;
    }
    if (nonce !== null && nonce.value.trim() === "") {
        nonce.value = encode(crypto.getRandomValues(new Uint8Array(SEED_BYTES)));
    }
    const signed = new Uint8Array(await crypto.subtle.sign(ED25519, testKey, utf8(nonce?.value.trim() ?? "")));
    if (signature !== null) {
        signature.value = encode(signed);
    }
    if (key !== null) {
        key.value = testPublic;
    }
    await checkProof(root);
};

export const mountTools = function mountTools(root: HTMLElement): void {
    root.querySelector("[data-keygen]")?.addEventListener("click", () => {
        void makeKey(root);
    });
    root.querySelector("[data-grant-read]")?.addEventListener("click", () => {
        void readGrant(root);
    });
    root.querySelector("[data-proof-check]")?.addEventListener("click", () => {
        void checkProof(root);
    });
    root.querySelector("[data-proof-sign]")?.addEventListener("click", () => {
        void signProof(root);
    });
};
