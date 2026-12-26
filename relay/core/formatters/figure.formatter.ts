const LABELS: Readonly<Record<string, string>> = {
    account_changed: "Account changed",
    auth_failed: "Handshake refused",
    auth_timeout: "Handshake timed out",
    bad_request: "Bad request",
    clan_unverified: "Clan not verified",
    client_closed: "Closed by the client",
    connection_lost: "Connection lost",
    grant_revoked: "Grant revoked",
    identity_stale: "Identity out of date",
    identity_timeout: "Did not identify",
    logged_out: "Logged out",
    logged_out_flood: "Sent while logged out",
    no_plugin_online: "No plugin online",
    ok: "Completed",
    other: "Other",
    pong_timeout: "Ping not answered",
    protocol_mismatch: "Outdated protocol",
    reidentify_ignored: "Ignored re-identify",
    replaced: "Replaced by a newer socket",
    restart: "Restarted",
    slow: "Slow responses",
    throttled: "Rate-limited",
    timed_out: "Timed out",
    unauthed_flood: "Sent before identifying",
    unauthenticated: "Not identified",
    unauthorized: "Unauthorized",
    unreachable: "Unreachable",
    withdrawn: "Withdrawn",
};

const BYTE_UNITS = ["B", "kB", "MB", "GB", "TB", "PB"] as const;
const BYTE_STEP = 1000;
const SECONDS_PER_MINUTE = 60;
const SECONDS_PER_HOUR = 3600;
const SECONDS_PER_DAY = 86400;

export const number = new Intl.NumberFormat();
export const decimal = new Intl.NumberFormat(undefined, { maximumFractionDigits: 1 });
export const percent = new Intl.NumberFormat(undefined, { maximumFractionDigits: 2, style: "percent" });
export const share = new Intl.NumberFormat(undefined, { maximumFractionDigits: 1, style: "percent" });
export const dateTime = new Intl.DateTimeFormat(undefined, { dateStyle: "medium", timeStyle: "medium" });
export const shortTime = new Intl.DateTimeFormat(undefined, { dateStyle: "short", timeStyle: "short" });
const utcDate = new Intl.DateTimeFormat(undefined, { dateStyle: "medium", timeZone: "UTC" });

export const utcDay = function utcDay(startMs: number): string {
    return `${utcDate.format(startMs)} UTC`;
};

export const bytes = function bytes(amount: number): string {
    let value = amount;
    let unit = 0;
    while (value >= BYTE_STEP && unit < BYTE_UNITS.length - 1) {
        value /= BYTE_STEP;
        unit += 1;
    }
    return `${decimal.format(value)} ${BYTE_UNITS[unit] ?? ""}`;
};

export const duration = function duration(seconds: number): string {
    const total = Math.max(0, Math.floor(seconds));
    const days = Math.floor(total / SECONDS_PER_DAY);
    const hours = Math.floor((total % SECONDS_PER_DAY) / SECONDS_PER_HOUR);
    const minutes = Math.floor((total % SECONDS_PER_HOUR) / SECONDS_PER_MINUTE);
    if (days > 0) {
        return `${String(days)}d ${String(hours)}h`;
    }
    if (hours > 0) {
        return `${String(hours)}h ${String(minutes)}m`;
    }
    if (minutes > 0) {
        return `${String(minutes)}m ${String(total % SECONDS_PER_MINUTE)}s`;
    }
    return `${String(total)}s`;
};

const SPANS: readonly (readonly [number, string])[] = [
    [SECONDS_PER_DAY, "day"],
    [SECONDS_PER_HOUR, "hour"],
    [SECONDS_PER_MINUTE, "minute"],
    [1, "second"],
];

export const words = function words(seconds: number): string {
    const total = Math.max(0, Math.round(seconds));
    const [size, unit] = SPANS.find(([step]) => total % step === 0 && total >= step) ?? [1, "second"];
    const count = total / size;
    return `${number.format(count)} ${unit}${count === 1 ? "" : "s"}`;
};

export const perSecond = function perSecond(value: number): string {
    return `${decimal.format(value)}/s`;
};

export const whole = function whole(value: number): string {
    return number.format(Math.round(value));
};

type Formatter = (value: number) => string;

const FORMATS: Readonly<Record<string, Formatter>> = {
    byterate: (value) => `${bytes(value)}/s`,
    bytes,
    count: (value) => number.format(value),
    duration,
    factor: (value) => `${decimal.format(value)}x`,
    interval: (value) => (value > 0 ? words(1 / value) : "-"),
    ms: (value) => `${decimal.format(value)} ms`,
    rate: perSecond,
    ratio: (value) => percent.format(value),
    time: (value) => (value > 0 ? dateTime.format(new Date(value)) : "-"),
    words,
};

export const format = function format(value: unknown, kind: string | undefined): string {
    if (value === undefined || value === null || value === "") {
        return "-";
    }
    const formatter = kind === undefined ? undefined : FORMATS[kind];
    if (formatter !== undefined && typeof value === "number") {
        return formatter(value);
    }
    return String(value);
};

const spaced = function spaced(key: string): string {
    let out = "";
    for (const character of key) {
        if (character === "_") {
            out += " ";
        } else if (character >= "A" && character <= "Z") {
            out += ` ${character.toLowerCase()}`;
        } else {
            out += character;
        }
    }
    return out;
};

export const label = function label(key: string): string {
    const known = LABELS[key];
    if (known !== undefined) {
        return known;
    }
    const text = spaced(key);
    return text.charAt(0).toUpperCase() + text.slice(1);
};
