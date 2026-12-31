use std::rc::Rc;

use js_sys::Date;
use wasm_bindgen::JsValue;
use web_sys::{Element, HtmlElement};

use crate::clock_adapter::{every, now_ms};
use crate::element_adapter::{all, one, put, set_class, set_text, whole};
use crate::figure_adapter::{News, connect};
use crate::figure_formatter::duration;
use crate::figure_view::paint;
use crate::flow_view::flow;
use crate::hint_view::hint_map_rows;
use crate::json_types::Json;
use crate::panel_state::Panel;

const TICK_MS: i32 = 1000;
const MS_PER_SECOND: f64 = 1000.0;
const STALE: &str = "body.stale";

fn show_last(root: &Element, panel: &Panel, is_shown: bool) {
    let at_ms = panel.latest_ms.get();
    let Some(holder) = one::<HtmlElement>(root, "[data-last]") else {
        return;
    };
    let is_told = is_shown && at_ms > 0.0;
    holder.set_hidden(!is_told);
    if let Some(at) = one::<Element>(root, "[data-last-at]").filter(|_| is_told) {
        let moment = String::from(Date::new(&JsValue::from_f64(at_ms)).to_iso_string());
        put(&at, "datetime", &moment);
        set_text(&at, &panel.figures.borrow().moment(at_ms));
    }
}

fn set_status(root: &Element, state: &str, text: &str) {
    if let Some(pill) = one::<Element>(root, "#status") {
        pill.set_class_name(&format!("pill pill--{state}"));
        set_text(&pill, text);
    }
}

fn is_stale(root: &Element) -> bool {
    one::<Element>(root, STALE).is_some()
}

fn set_state(root: &Element, panel: &Panel, is_online: bool) {
    if let Some(body) = one::<Element>(root, "body") {
        set_class(&body, "stale", !is_online);
    }
    show_last(root, panel, !is_online);
    if is_online {
        set_status(root, "good", "Online");
    } else {
        set_status(root, "bad", "Unreachable");
    }
}

fn tick_uptime(root: &Element, panel: &Panel) {
    let started = panel.latest.borrow().at("relay.startedAtMs").number();
    let place = one::<Element>(root, "[data-uptime]").filter(|_| !is_stale(root));
    if let (Some(started), Some(place)) = (started, place) {
        set_text(&place, &duration((now_ms() - started) / MS_PER_SECOND));
    }
}

pub fn repaint(root: &Element, panel: &Panel) {
    paint(root, &panel.latest.borrow(), &panel.figures.borrow());
}

pub fn retell(root: &Element, panel: &Panel) {
    let read = panel.read.borrow().clone();
    if read != Json::Nothing {
        *panel.latest.borrow_mut() = panel.tally.borrow_mut().take(&read);
        repaint(root, panel);
        hint_map_rows(root, panel);
    }
}

fn receive(root: &Element, panel: &Panel, stats: Json) {
    flow(root, panel, &stats);
    *panel.latest.borrow_mut() = panel.tally.borrow_mut().take(&stats);
    *panel.read.borrow_mut() = stats;
    panel.latest_ms.set(now_ms());
    if let Some(body) = one::<Element>(root, "body") {
        set_class(&body, "loading", false);
    }
    set_state(root, panel, true);
    for part in all::<Element>(root, "header, [data-shown]") {
        repaint(&part, panel);
    }
    hint_map_rows(root, panel);
    tick_uptime(root, panel);
}

fn hear(root: &Element, panel: &Panel, news: News) {
    match news {
        News::Figures(stats) => {
            panel.pulse.borrow_mut().hear(now_ms());
            receive(root, panel, stats);
        }
        News::Alive => {
            panel.pulse.borrow_mut().hear(now_ms());
            if is_stale(root) && *panel.latest.borrow() != Json::Nothing {
                set_state(root, panel, true);
            }
        }
        News::Failed => panel.pulse.borrow_mut().fail(now_ms()),
    }
}

pub fn watch(panel: &Rc<Panel>) {
    let hearing = Rc::clone(panel);
    connect(move |news| {
        if let Some(root) = whole() {
            hear(&root, &hearing, news);
        }
    });
    let ticking = Rc::clone(panel);
    every(TICK_MS, move || {
        let Some(root) = whole() else {
            return;
        };
        if ticking.pulse.borrow().is_lost(now_ms()) && !is_stale(&root) {
            set_state(&root, &ticking, false);
        }
        tick_uptime(&root, &ticking);
    });
}
