use std::collections::HashMap;

use crate::json_types::Json;

use crate::figure_types::{Kind, Language};

const BYTE_UNITS: [&str; 6] = ["B", "kB", "MB", "GB", "TB", "PB"];
const BYTE_STEP: f64 = 1000.0;
const SECONDS_PER_MINUTE: f64 = 60.0;
const SECONDS_PER_HOUR: f64 = 3600.0;
const SECONDS_PER_DAY: f64 = 86400.0;
const SPANS: [(f64, &str); 3] = [
    (SECONDS_PER_DAY, "day"),
    (SECONDS_PER_HOUR, "hour"),
    (SECONDS_PER_MINUTE, "minute"),
];
const UNIT_SUFFIXES: [(&str, Kind); 3] = [
    ("Seconds", Kind::Duration),
    ("BytesMax", Kind::Bytes),
    ("PerSecond", Kind::Rate),
];
const NUMBER_FRACTION: u32 = 3;
const NOTHING: &str = "-";
const RATIO_STEP: f64 = 0.0001;
const SHARE_STEP: f64 = 0.001;
const TENTHS: f64 = 10.0;
const EXACT_WITHIN: f64 = 1e-6;

pub fn duration(seconds: f64) -> String {
    let total = seconds.floor().max(0.0);
    let days = (total / SECONDS_PER_DAY).floor();
    let hours = (total % SECONDS_PER_DAY / SECONDS_PER_HOUR).floor();
    let minutes = (total % SECONDS_PER_HOUR / SECONDS_PER_MINUTE).floor();
    if days > 0.0 {
        format!("{days}d {hours}h")
    } else if hours > 0.0 {
        format!("{hours}h {minutes}m")
    } else if minutes > 0.0 {
        format!("{minutes}m {}s", total % SECONDS_PER_MINUTE)
    } else {
        format!("{total}s")
    }
}

fn unit_of(key: &str) -> Option<(&str, Kind)> {
    UNIT_SUFFIXES
        .iter()
        .find_map(|(suffix, kind)| key.strip_suffix(suffix).map(|name| (name, *kind)))
}

fn spaced(key: &str) -> String {
    let mut out = String::with_capacity(key.len());
    for (index, character) in key.chars().enumerate() {
        match character {
            '_' => out.push(' '),
            'A'..='Z' if index > 0 => {
                out.push(' ');
                out.push(character.to_ascii_lowercase());
            }
            _ if index == 0 => out.extend(character.to_uppercase()),
            _ => out.push(character),
        }
    }
    out
}

pub struct Figures {
    language: Box<dyn Language>,
    texts: HashMap<String, String>,
}

impl Figures {
    pub fn new(language: Box<dyn Language>) -> Self {
        Self {
            language,
            texts: HashMap::new(),
        }
    }

    pub fn learn(&mut self, lists: &Json) {
        for entry in lists.list().iter().flat_map(|list| list.at("words").list()) {
            self.texts.insert(
                entry.at("word").text().to_owned(),
                entry.at("text").text().to_owned(),
            );
        }
    }

    pub fn label(&self, key: &str) -> String {
        self.texts.get(key).cloned().unwrap_or_else(|| spaced(key))
    }

    pub fn number(&self, value: f64) -> String {
        self.language.number(value, NUMBER_FRACTION)
    }

    pub fn share(&self, value: f64) -> String {
        self.portion(value, 1, SHARE_STEP)
    }

    pub fn moment(&self, at_ms: f64) -> String {
        self.language.moment(at_ms)
    }

    pub fn short_moment(&self, at_ms: f64) -> String {
        self.language.short_moment(at_ms)
    }

    pub fn utc_day(&self, at_ms: f64) -> String {
        format!("{} UTC", self.language.utc_date(at_ms))
    }

    pub fn show(&self, value: f64, kind: Kind) -> String {
        match kind {
            Kind::ByteRate => format!("{}/s", self.bytes(value)),
            Kind::Bytes => self.bytes(value),
            Kind::Count => self.number(value),
            Kind::Duration => duration(value),
            Kind::Factor => format!("{}x", self.decimal(value)),
            Kind::Interval if value > 0.0 => self.words(1.0 / value),
            Kind::Milliseconds => format!("{} ms", self.decimal(value)),
            Kind::Rate => self.rate(value),
            Kind::Ratio => self.portion(value, 2, RATIO_STEP),
            Kind::Time if value > 0.0 => self.moment(value),
            Kind::Interval | Kind::Time => NOTHING.to_owned(),
            Kind::Whole => self.number((value + 0.5).floor()),
            Kind::Words => self.words(value),
        }
    }

    pub fn told(&self, value: &Json, kind: Option<Kind>) -> String {
        match value {
            Json::Number(number) => {
                kind.map_or_else(|| number.to_string(), |kind| self.show(*number, kind))
            }
            Json::Text(text) if !text.is_empty() => text.clone(),
            Json::Flag(flag) => flag.to_string(),
            _ => NOTHING.to_owned(),
        }
    }

    pub fn plain_value(&self, key: &str, value: f64) -> String {
        unit_of(key).map_or_else(|| self.decimal(value), |(_, kind)| self.show(value, kind))
    }

    pub fn plain_label(&self, key: &str) -> String {
        self.label(unit_of(key).map_or(key, |(name, _)| name))
    }

    fn rate(&self, value: f64) -> String {
        let is_whole = |number: f64| (number - number.round()).abs() < EXACT_WITHIN;
        if value <= 0.0 || value >= 1.0 || is_whole(value * TENTHS) {
            return format!("{}/s", self.decimal(value));
        }
        let seconds = 1.0 / value;
        if is_whole(seconds) {
            return format!("1 per {}", self.words(seconds));
        }
        format!("{}/s", self.number(value))
    }

    fn portion(&self, value: f64, fraction: u32, step: f64) -> String {
        let half = step / 2.0;
        if value > 0.0 && value < half {
            return format!("<{}", self.language.percent(step, fraction));
        }
        if value < 1.0 && value >= 1.0 - half {
            return format!(">{}", self.language.percent(1.0 - step, fraction));
        }
        self.language.percent(value, fraction)
    }

    fn decimal(&self, value: f64) -> String {
        self.language.number(value, 1)
    }

    fn bytes(&self, amount: f64) -> String {
        let mut value = amount;
        let mut units = BYTE_UNITS.iter().peekable();
        let mut unit = units.next();
        while value >= BYTE_STEP && units.peek().is_some() {
            value /= BYTE_STEP;
            unit = units.next();
        }
        format!("{} {}", self.decimal(value), unit.unwrap_or(&""))
    }

    fn words(&self, seconds: f64) -> String {
        let total = (seconds + 0.5).floor().max(0.0);
        let (size, unit) = SPANS
            .iter()
            .find(|(size, _)| total >= *size && total % size <= 0.0)
            .map_or((1.0, "second"), |span| *span);
        let count = total / size;
        let plural = if (count - 1.0).abs() < 0.5 { "" } else { "s" };
        format!("{} {unit}{plural}", self.number(count))
    }
}

#[cfg(test)]
#[path = "../tests/figure.test.rs"]
mod tests;
