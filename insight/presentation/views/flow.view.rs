use wasm_bindgen::JsCast;
use web_sys::Element;

use crate::element_adapter::{all, on, page, set_class};
use crate::json_types::Json;
use crate::panel_state::Panel;

const IN_CLASS: &str = "flow--in";
const OUT_CLASS: &str = "flow--out";

fn pulse(figure: &Element, class: &str) {
    set_class(figure, class, false);
    figure.get_bounding_client_rect();
    set_class(figure, class, true);
}

pub fn flow(root: &Element, panel: &Panel, stats: &Json) {
    let told = (
        stats.at("totals.eventsAccepted").number(),
        stats.at("totals.eventsDelivered").number(),
    );
    let before = panel.flowed.replace(told);
    let grew = |now: Option<f64>, then: Option<f64>| now.zip(then).is_some_and(|(a, b)| a > b);
    for figure in all::<Element>(root, "[data-flow=live]") {
        if grew(told.0, before.0) {
            pulse(&figure, IN_CLASS);
        }
        if grew(told.1, before.1) {
            pulse(&figure, OUT_CLASS);
        }
    }
}

pub fn watch_flow() {
    let Some(page) = page() else {
        return;
    };
    on(&page, "animationend", |event| {
        let node = event
            .target()
            .and_then(|target| target.dyn_into::<Element>().ok())
            .filter(|node| {
                node.matches("[data-flow=live] .flow__node")
                    .unwrap_or(false)
            });
        if let Some(figure) = node.and_then(|node| node.closest("[data-flow]").ok().flatten()) {
            set_class(&figure, IN_CLASS, false);
            set_class(&figure, OUT_CLASS, false);
        }
    });
}
