import {fill} from "./code.ts";
import {dateTime, duration} from "./format.ts";
import {getJSON, pick, stringOf} from "./json.ts";

const ED25519 = {"name": "Ed25519"} as const;
const SEED_BYTES = 32;
const GRANT_FIELDS = 4;
const MS_PER_SECOND = 1000;

let testKey: CryptoKey | null = null;
let testPublic = "";
let testSeed = "";

function showTestKey (root: ParentNode): void {

    if (testPublic === "") {

        return;

    }
    fill(
        root,
        "consumerKey",
        testPublic
    );
    fill(
        root,
        "privateSeed",
        testSeed
    );
    const out = root.querySelector<HTMLElement>("[data-keygen-out]");
    if (out !== null) {

        out.hidden = false;

    }

}

function encode (bytes: Uint8Array): string {

    let binary = "";
    for (const byte of bytes) {

        binary += String.fromCodePoint(byte);

    }
    return btoa(binary).replaceAll(
        "+",
        "-"
    ).
        replaceAll(
            "/",
            "_"
        ).
        replace(
            /=+$/u,
            ""
        );

}

function decode (text: string): Uint8Array<ArrayBuffer> {

    const base64 = text.trim().replaceAll(
        "-",
        "+"
    ).
        replaceAll(
            "_",
            "/"
        );
    const binary = atob(base64 + "=".repeat((4 - base64.length % 4) % 4));
    const bytes = new Uint8Array(binary.length);
    for (let i = 0; i < binary.length; i += 1) {

        bytes[i] = binary.codePointAt(i) ?? 0;

    }
    return bytes;

}

function utf8 (text: string): Uint8Array<ArrayBuffer> {

    const encoded = new TextEncoder().encode(text);
    const bytes = new Uint8Array(encoded.length);
    bytes.set(encoded);
    return bytes;

}

async function verifyWith (publicKey: string, message: Uint8Array<ArrayBuffer>, signature: string): Promise<boolean> {

    const key = await crypto.subtle.importKey(
        "raw",
        decode(publicKey),
        ED25519,
        false,
        ["verify"]
    );
    return crypto.subtle.verify(
        ED25519,
        key,
        decode(signature),
        message
    );

}

function row (list: HTMLElement, term: string, value: string, className?: string): void {

    const dt = document.createElement("dt");
    dt.textContent = term;
    const dd = document.createElement("dd");
    dd.textContent = value;
    if (className !== undefined) {

        dd.className = className;

    }
    list.append(
        dt,
        dd
    );

}

function note (element: HTMLElement | null, text: string): void {

    if (element !== null) {

        element.textContent = text;
        element.hidden = false;

    }

}

async function makeKey (root: HTMLElement): Promise<void> {

    const out = root.querySelector<HTMLElement>("[data-keygen-out]");
    const status = root.querySelector<HTMLElement>("[data-keygen-note]");
    try {

        const pair = await crypto.subtle.generateKey(
            ED25519,
            true,
            [
                "sign",
                "verify"
            ]
        );
        if (!("privateKey" in pair)) {

            throw new Error("no key pair");

        }
        testKey = pair.privateKey;
        const publicRaw = new Uint8Array(await crypto.subtle.exportKey(
            "raw",
            pair.publicKey
        ));
        const pkcs8 = new Uint8Array(await crypto.subtle.exportKey(
            "pkcs8",
            pair.privateKey
        ));
        testPublic = encode(publicRaw);
        testSeed = encode(pkcs8.slice(-SEED_BYTES));
        showTestKey(root);
        if (out !== null) {

            out.hidden = false;

        }
        note(
            status,
            "The examples on this page now carry this public key."
        );

    } catch {

        note(
            status,
            "This browser cannot make Ed25519 keys. Use the commands above on your server."
        );

    }

}

function expiryText (expiresAt: number): string {

    const left = (expiresAt - Date.now()) / MS_PER_SECOND;
    const when = dateTime.format(new Date(expiresAt));
    return left > 0
        ? `${when}, in ${duration(left)}`
        : `${when}, expired`;

}

async function readGrant (root: HTMLElement): Promise<void> {

    const input = root.querySelector<HTMLTextAreaElement>("[data-grant-input]");
    const out = root.querySelector<HTMLElement>("[data-grant-out]");
    if (input === null || out === null) {

        return;

    }
    out.replaceChildren();
    out.hidden = false;
    const [
        payloadPart = "",
        signaturePart = ""
    ] = input.value.trim().split(".");
    let fields: string[] = [];
    try {

        fields = new TextDecoder().decode(decode(payloadPart)).
            split("\n");

    } catch {

        fields = [];

    }
    if (fields.length !== GRANT_FIELDS || signaturePart === "") {

        row(
            out,
            "Result",
            "This is not a grant. A grant is two base64url parts joined by a dot.",
            "bad"
        );
        return;

    }
    const [
        clan = "",
        consumerKey = "",
        issuedAt = "0",
        expiresAt = "0"
    ] = fields;
    row(
        out,
        "Clan",
        clan
    );
    row(
        out,
        "Consumer key",
        consumerKey,
        "key"
    );
    row(
        out,
        "Issued",
        dateTime.format(new Date(Number(issuedAt)))
    );
    row(
        out,
        "Expires",
        expiryText(Number(expiresAt))
    );
    try {

        const relayKey = stringOf(pick(
            await getJSON("/v1/stats"),
            "relay.signingKey"
        ));
        const valid = await verifyWith(
            relayKey,
            decode(payloadPart),
            signaturePart
        );
        row(
            out,
            "Signature",
            valid
                ? "Signed by this relay"
                : "Not signed by this relay",
            valid
                ? "good"
                : "bad"
        );

    } catch {

        row(
            out,
            "Signature",
            "Could not be checked in this browser.",
            "bad"
        );

    }

}

async function checkProof (root: HTMLElement): Promise<void> {

    const value = (name: string): string => root.querySelector<HTMLInputElement>(`[data-proof="${name}"]`)?.value.trim() ?? "";
    const result = root.querySelector<HTMLElement>("[data-proof-result]");
    try {

        const valid = await verifyWith(
            value("key"),
            utf8(value("nonce")),
            value("signature")
        );
        note(
            result,
            valid
                ? "The signature is valid for this key and nonce."
                : "The signature does not match this key and nonce."
        );
        result?.classList.toggle(
            "good",
            valid
        );
        result?.classList.toggle(
            "bad",
            !valid
        );

    } catch {

        note(
            result,
            "The key or the signature is not valid base64url Ed25519 data."
        );
        result?.classList.add("bad");

    }

}

async function signProof (root: HTMLElement): Promise<void> {

    const result = root.querySelector<HTMLElement>("[data-proof-result]");
    const nonce = root.querySelector<HTMLInputElement>("[data-proof=\"nonce\"]");
    const signature = root.querySelector<HTMLInputElement>("[data-proof=\"signature\"]");
    const key = root.querySelector<HTMLInputElement>("[data-proof=\"key\"]");
    if (testKey === null) {

        note(
            result,
            "Make a test key in step 2 first."
        );
        return;

    }
    if (nonce !== null && nonce.value.trim() === "") {

        nonce.value = encode(crypto.getRandomValues(new Uint8Array(SEED_BYTES)));

    }
    const signed = new Uint8Array(await crypto.subtle.sign(
        ED25519,
        testKey,
        utf8(nonce?.value.trim() ?? "")
    ));
    if (signature !== null) {

        signature.value = encode(signed);

    }
    if (key !== null) {

        key.value = testPublic;

    }
    await checkProof(root);

}

export function mountTools (root: HTMLElement): void {

    showTestKey(root);
    root.querySelector("[data-keygen]")?.addEventListener(
        "click",
        () => {

            void makeKey(root);

        }
    );
    root.querySelector("[data-grant-read]")?.addEventListener(
        "click",
        () => {

            void readGrant(root);

        }
    );
    root.querySelector("[data-proof-check]")?.addEventListener(
        "click",
        () => {

            void checkProof(root);

        }
    );
    root.querySelector("[data-proof-sign]")?.addEventListener(
        "click",
        () => {

            void signProof(root);

        }
    );

}
