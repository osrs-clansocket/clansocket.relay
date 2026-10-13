const LABELS: Readonly<Record<string, string>> = {
    "ok": "Completed",
    "no_plugin_online": "No plugin online",
    "timed_out": "Timed out",
    "throttled": "Rate-limited",
    "unauthorized": "Unauthorized",
    "bad_request": "Bad request",
    "withdrawn": "Withdrawn",
    "client_closed": "Closed by the client",
    "connection_lost": "Connection lost",
    "pong_timeout": "Ping not answered",
    "identity_timeout": "Did not identify",
    "protocol_mismatch": "Outdated protocol",
    "account_changed": "Account changed",
    "unauthed_flood": "Sent before identifying",
    "reidentify_ignored": "Ignored re-identify",
    "logged_out_flood": "Sent while logged out",
    "auth_failed": "Handshake refused",
    "auth_timeout": "Handshake timed out",
    "grant_revoked": "Grant revoked",
    "unauthenticated": "Not identified",
    "clan_unverified": "Clan not verified",
    "identity_stale": "Identity out of date",
    "logged_out": "Logged out",
    "unreachable": "Unreachable",
    "slow": "Slow responses",
    "restart": "Restarted",
    "other": "Other"
};

const BYTE_UNITS = [
    "B",
    "kB",
    "MB",
    "GB",
    "TB",
    "PB"
] as const;
const BYTE_STEP = 1000;
const SECONDS_PER_MINUTE = 60;
const SECONDS_PER_HOUR = 3600;
const SECONDS_PER_DAY = 86400;

export const number = new Intl.NumberFormat();
export const decimal = new Intl.NumberFormat(
    undefined,
    {"maximumFractionDigits": 1}
);
export const percent = new Intl.NumberFormat(
    undefined,
    {"style": "percent",
        "maximumFractionDigits": 2}
);
export const share = new Intl.NumberFormat(
    undefined,
    {"style": "percent",
        "maximumFractionDigits": 1}
);
export const dateTime = new Intl.DateTimeFormat(
    undefined,
    {"dateStyle": "medium",
        "timeStyle": "medium"}
);
export const shortTime = new Intl.DateTimeFormat(
    undefined,
    {"dateStyle": "short",
        "timeStyle": "short"}
);

export function bytes (amount: number): string {

    let value = amount;
    let unit = 0;
    while (value >= BYTE_STEP && unit < BYTE_UNITS.length - 1) {

        value /= BYTE_STEP;
        unit += 1;

    }
    return `${decimal.format(value)} ${BYTE_UNITS[unit] ?? ""}`;

}

export function duration (seconds: number): string {

    const total = Math.max(
        0,
        Math.floor(seconds)
    );
    const days = Math.floor(total / SECONDS_PER_DAY);
    const hours = Math.floor(total % SECONDS_PER_DAY / SECONDS_PER_HOUR);
    const minutes = Math.floor(total % SECONDS_PER_HOUR / SECONDS_PER_MINUTE);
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

}

const SPANS: readonly (readonly [number, string])[] = [
    [
        SECONDS_PER_DAY,
        "day"
    ],
    [
        SECONDS_PER_HOUR,
        "hour"
    ],
    [
        SECONDS_PER_MINUTE,
        "minute"
    ],
    [
        1,
        "second"
    ]
];

export function words (seconds: number): string {

    const total = Math.max(
        0,
        Math.round(seconds)
    );
    const [
        size,
        unit
    ] = SPANS.find(([step]) => total % step === 0 && total >= step) ?? [
        1,
        "second"
    ];
    const count = total / size;
    return `${number.format(count)} ${unit}${count === 1
        ? ""
        : "s"}`;

}

export function perSecond (value: number): string {

    return `${decimal.format(value)}/s`;

}

export function whole (value: number): string {

    return number.format(Math.round(value));

}

type Formatter = (value: number) => string;

const FORMATS: Readonly<Record<string, Formatter>> = {
    "count": (value) => number.format(value),
    "rate": perSecond,
    bytes,
    "byterate": (value) => `${bytes(value)}/s`,
    "ms": (value) => `${decimal.format(value)} ms`,
    duration,
    words,
    "interval": (value) => value > 0
        ? words(1 / value)
        : "-",
    "ratio": (value) => percent.format(value),
    "factor": (value) => `${decimal.format(value)}x`,
    "time": (value) => value > 0
        ? dateTime.format(new Date(value))
        : "-"
};

export function format (value: unknown, kind: string | undefined): string {

    if (value === undefined || value === null || value === "") {

        return "-";

    }
    const formatter = kind === undefined
        ? undefined
        : FORMATS[kind];
    if (formatter !== undefined && typeof value === "number") {

        return formatter(value);

    }
    return String(value);

}

function spaced (key: string): string {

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

}

export function label (key: string): string {

    const known = LABELS[key];
    if (known !== undefined) {

        return known;

    }
    const text = spaced(key);
    return text.charAt(0).toUpperCase() + text.slice(1);

}
