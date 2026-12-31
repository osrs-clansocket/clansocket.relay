use js_sys::{Array, Date, Function, Intl, Object, Reflect};
use wasm_bindgen::JsValue;

use crate::figure_types::Language;

pub struct BrowserLanguage {
    numbers: [Function; 2],
    percents: [Function; 2],
    moment: Function,
    short_moment: Function,
    utc_date: Function,
}

fn options(pairs: &[(&str, JsValue)]) -> Object {
    let held = Object::new();
    for (name, value) in pairs {
        drop(Reflect::set(&held, &JsValue::from_str(name), value));
    }
    held
}

fn numbers(style: &str, fraction: u32) -> Function {
    let chosen = options(&[
        ("maximumFractionDigits", JsValue::from(fraction)),
        ("style", JsValue::from_str(style)),
    ]);
    Intl::NumberFormat::new(&Array::new(), &chosen).format()
}

fn dates(pairs: &[(&str, &str)]) -> Function {
    let named: Vec<(&str, JsValue)> = pairs
        .iter()
        .map(|(name, value)| (*name, JsValue::from_str(value)))
        .collect();
    Intl::DateTimeFormat::new(&Array::new(), &options(&named)).format()
}

fn told(format: &Function, value: &JsValue) -> String {
    format
        .call1(&JsValue::UNDEFINED, value)
        .ok()
        .and_then(|text| text.as_string())
        .unwrap_or_default()
}

fn dated(format: &Function, at_ms: f64) -> String {
    told(format, &Date::new(&JsValue::from_f64(at_ms)))
}

impl BrowserLanguage {
    pub fn new() -> Self {
        Self {
            numbers: [numbers("decimal", 1), numbers("decimal", 3)],
            percents: [numbers("percent", 1), numbers("percent", 2)],
            moment: dates(&[("dateStyle", "medium"), ("timeStyle", "medium")]),
            short_moment: dates(&[("dateStyle", "short"), ("timeStyle", "short")]),
            utc_date: dates(&[("dateStyle", "medium"), ("timeZone", "UTC")]),
        }
    }
}

impl Language for BrowserLanguage {
    fn number(&self, value: f64, fraction: u32) -> String {
        let [short, long] = &self.numbers;
        told(
            if fraction > 1 { long } else { short },
            &JsValue::from_f64(value),
        )
    }

    fn percent(&self, value: f64, fraction: u32) -> String {
        let [short, long] = &self.percents;
        told(
            if fraction > 1 { long } else { short },
            &JsValue::from_f64(value),
        )
    }

    fn moment(&self, at_ms: f64) -> String {
        dated(&self.moment, at_ms)
    }

    fn short_moment(&self, at_ms: f64) -> String {
        dated(&self.short_moment, at_ms)
    }

    fn utc_date(&self, at_ms: f64) -> String {
        dated(&self.utc_date, at_ms)
    }
}
