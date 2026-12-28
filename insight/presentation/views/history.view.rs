use std::rc::Rc;

use web_sys::{Element, HtmlElement};

use crate::chart_widget::{Series, series_chart};
use crate::clock_adapter::now_ms;
use crate::element_adapter::{all, data, mark_current, one, set_text};
use crate::element_builder::{Tag, joined};
use crate::figure_formatter::Figures;
use crate::figure_types::Kind;
use crate::http_adapter::{ask, json};
use crate::incident_builder::incident_row;
use crate::json_types::Json;
use crate::panel_state::Panel;
use crate::tab_resolver::hash_param;

const RANGES: [(&str, &str); 4] = [
    ("24h", "24 hours"),
    ("7d", "7 days"),
    ("30d", "30 days"),
    ("90d", "90 days"),
];
const INCIDENT_COLUMNS: u32 = 4;
const GOOD_UPTIME: f64 = 0.999;
const OK_UPTIME: f64 = 0.99;
const SERIES: [Series; 6] = [
    series("Probe latency", "latencyMs", Kind::Milliseconds, true),
    series("Plugins online", "plugins", Kind::Whole, true),
    series("Open streams", "streams", Kind::Whole, true),
    series("Events in", "eventsIn", Kind::Rate, true),
    series("Events out", "eventsOut", Kind::Rate, true),
    series("Data in", "bytesIn", Kind::ByteRate, false),
];

const fn series(title: &'static str, key: &'static str, kind: Kind, has_peak: bool) -> Series {
    Series {
        title,
        key,
        kind,
        has_peak,
    }
}

struct Hosts {
    state: HtmlElement,
    uptime: HtmlElement,
    strip: HtmlElement,
    incidents: HtmlElement,
    rows: HtmlElement,
    ranges: HtmlElement,
    charts: HtmlElement,
}

impl Hosts {
    fn of(root: &Element) -> Option<Self> {
        let host = |name: &str| one::<HtmlElement>(root, &format!("[data-history-{name}]"));
        Some(Self {
            state: host("state")?,
            uptime: host("uptime")?,
            strip: host("strip")?,
            rows: one(root, "[data-history-incidents] tbody")?,
            incidents: host("incidents")?,
            ranges: host("ranges")?,
            charts: host("charts")?,
        })
    }

    fn say(&self, state: &str) {
        set_text(&self.state, state);
        self.state.set_hidden(state.is_empty());
        for host in [
            &self.charts,
            &self.incidents,
            &self.ranges,
            &self.strip,
            &self.uptime,
        ] {
            host.set_hidden(!state.is_empty());
        }
    }
}

struct Loaded {
    histories: Vec<Json>,
    incidents: Json,
}

async fn load() -> Option<Loaded> {
    let asked = RANGES.map(|(range, _)| ask(&format!("/v1/history?range={range}")));
    let listed = ask("/v1/incidents");
    let mut histories = Vec::with_capacity(asked.len());
    for history in asked {
        histories.push(json(history).await?);
    }
    Some(Loaded {
        histories,
        incidents: json(listed).await?,
    })
}

fn uptime_card(figures: &Figures, label: &str, history: &Json) -> Tag {
    let uptime = figures.told(history.at("uptime"), Some(Kind::Ratio));
    Tag::cell("div", "card", "")
        .add(Tag::cell(
            "span",
            "card__label",
            &format!("Uptime, {label}"),
        ))
        .add(Tag::cell("span", "card__value", &uptime))
}

fn day_mark(figures: &Figures, day: &Json) -> Tag {
    let uptime = day.at("uptime").number();
    let class = match uptime {
        None => "strip__day",
        Some(uptime) if uptime >= GOOD_UPTIME => "strip__day strip__day--good",
        Some(uptime) if uptime >= OK_UPTIME => "strip__day strip__day--ok",
        Some(_) => "strip__day strip__day--bad",
    };
    let told = uptime.map_or_else(
        || "no data".to_owned(),
        |uptime| figures.show(uptime, Kind::Ratio),
    );
    let date = figures.utc_day(day.at("startMs").number().unwrap_or(0.0));
    Tag::cell("span", class, "").with("title", &format!("{date}: {told}"))
}

fn draw(hosts: &Hosts, loaded: &Loaded, selected: usize, figures: &Figures) {
    let cards = RANGES
        .iter()
        .zip(&loaded.histories)
        .map(|((_, label), history)| uptime_card(figures, label, history));
    hosts.uptime.set_inner_html(&joined(cards));
    let days = loaded
        .histories
        .last()
        .map_or(&[][..], |history| history.at("days").list());
    let marks = days.iter().map(|day| day_mark(figures, day));
    hosts.strip.set_inner_html(&joined(marks));
    if let Some(history) = loaded.histories.get(selected) {
        let charts = SERIES
            .iter()
            .map(|series| series_chart(figures, history, series));
        hosts.charts.set_inner_html(&joined(charts));
    }
    let links: Vec<Element> = all(&hosts.ranges, "[data-range]");
    let held: Vec<String> = links.iter().map(|link| data(link, "range")).collect();
    let chosen = RANGES.get(selected).map(|(range, _)| (*range).to_owned());
    mark_current(&links, "true", |index| held.get(index) == chosen.as_ref());
    let list = loaded.incidents.at("incidents").list();
    let now = now_ms();
    let rows = list
        .iter()
        .map(|incident| incident_row(figures, incident, now, true));
    let none = Tag::empty_row("No incidents recorded", INCIDENT_COLUMNS);
    let is_empty = list.is_empty();
    hosts
        .rows
        .set_inner_html(&joined(rows.chain(is_empty.then_some(none))));
    hosts.say("");
    hosts.strip.set_hidden(days.is_empty());
}

pub async fn mount_history(root: Element, panel: Rc<Panel>) {
    let Some(hosts) = Hosts::of(&root) else {
        return;
    };
    let own = panel.history_asks.get() + 1;
    panel.history_asks.set(own);
    let asked = hash_param("range").unwrap_or_default();
    let selected = RANGES
        .iter()
        .position(|(range, _)| *range == asked)
        .unwrap_or(0);
    if !hosts.state.hidden() {
        hosts.say("Loading the history.");
    }
    let loaded = load().await;
    if own != panel.history_asks.get() {
        return;
    }
    match loaded {
        Some(loaded) => draw(&hosts, &loaded, selected, &panel.figures.borrow()),
        None => hosts.say("The history is unavailable right now. The live figures still update."),
    }
}

#[cfg(test)]
#[path = "../tests/history.test.rs"]
mod tests;
