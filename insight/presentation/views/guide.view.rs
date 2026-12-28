use wasm_bindgen::JsValue;
use web_sys::{Element, HtmlButtonElement, HtmlElement};

use crate::element_adapter::{
    all, append, bring, data, made, mark_current, on, one, put, set_class, set_text,
};
use crate::element_builder::{Tag, joined};
use crate::sequence_view::play;
use crate::tab_resolver::{hash_param, hash_tail};

const STEP_PARAM: &str = "step";
const STEP_PLACE: &str = "step-";

fn steps_of(guide: &Element) -> Vec<HtmlElement> {
    all(guide, "[data-step]")
}

fn remember(name: &str) {
    if let Some(Ok(history)) = web_sys::window().map(|window| window.history()) {
        let place = format!("#{STEP_PLACE}{name}");
        drop(history.replace_state_with_url(&JsValue::NULL, "", Some(&place)));
    }
}

fn set_pager(guide: &Element, steps: &[HtmlElement], at: usize) {
    if let Some(back) = one::<HtmlButtonElement>(guide, ".guide__prev") {
        back.set_disabled(at == 0);
    }
    if let Some(next) = one::<HtmlButtonElement>(guide, ".guide__next") {
        let following = steps.get(at + 1);
        next.set_disabled(following.is_none());
        let told = following.map_or_else(
            || "Done".to_owned(),
            |step| format!("Next: {}", data(step, "title")),
        );
        set_text(&next, &told);
    }
}

fn show(guide: &Element, wanted: usize, is_moved: bool) {
    let steps = steps_of(guide);
    let at = wanted.min(steps.len().saturating_sub(1));
    for (index, step) in steps.iter().enumerate() {
        step.set_hidden(index != at);
    }
    let items: Vec<Element> = all(guide, ".guide__item");
    mark_current(&items, "step", |index| index == at);
    for (index, item) in items.iter().enumerate() {
        set_class(item, "is-done", index < at);
    }
    set_pager(guide, &steps, at);
    put(guide, "data-at", &at.to_string());
    let Some(current) = steps.get(at).filter(|_| is_moved) else {
        return;
    };
    remember(&data(current, "step"));
    if let Some(heading) = one::<HtmlElement>(current, "h3") {
        drop(heading.focus());
    }
    bring(guide);
    for figure in all::<Element>(current, "[data-seq]") {
        play(&figure);
    }
}

fn index(guide: &Element) {
    let Some(list) = one::<Element>(guide, "[data-guide-index]") else {
        return;
    };
    let entries = steps_of(guide);
    let items = entries.iter().enumerate().map(|(at, step)| {
        let entry = Tag::button("guide__item", "")
            .add(Tag::cell("span", "guide__num", &(at + 1).to_string()))
            .text(&data(step, "title"));
        Tag::new("li").add(entry)
    });
    list.set_inner_html(&joined(items));
    for (at, item) in all::<Element>(&list, ".guide__item").iter().enumerate() {
        let guide = guide.clone();
        on(item, "click", move |_| show(&guide, at, true));
    }
}

fn pager(guide: &Element) {
    let Some(body) = one::<Element>(guide, ".guide__body") else {
        return;
    };
    if one::<Element>(&body, ".guide__pager").is_some() {
        return;
    }
    let bar = Tag::cell("div", "guide__pager", "")
        .add(Tag::button("button guide__prev", "Back"))
        .add(Tag::button("button guide__next", "Next"));
    let Some(bar) = made(&bar) else {
        return;
    };
    append(&body, &bar);
    for (selector, is_forward) in [(".guide__prev", false), (".guide__next", true)] {
        if let Some(control) = one::<Element>(&bar, selector) {
            let guide = guide.clone();
            on(&control, "click", move |_| {
                let at: usize = data(&guide, "at").parse().unwrap_or(0);
                let next = if is_forward {
                    at + 1
                } else {
                    at.saturating_sub(1)
                };
                show(&guide, next, true);
            });
        }
    }
}

fn step_named(guide: &Element, wanted: Option<&String>) -> Option<usize> {
    let steps = steps_of(guide);
    let mut names = steps.iter().map(|step| data(step, "step"));
    names.position(|name| Some(&name) == wanted)
}

pub fn mount_guide(root: &Element) {
    for guide in all::<Element>(root, "[data-guide]") {
        for heading in all::<Element>(&guide, "[data-step] > h3") {
            put(&heading, "tabindex", "-1");
        }
        index(&guide);
        pager(&guide);
        let wanted = hash_tail(STEP_PLACE).or_else(|| hash_param(STEP_PARAM));
        let start = step_named(&guide, wanted.as_ref());
        set_class(&guide, "guide--live", true);
        show(&guide, start.unwrap_or(0), false);
    }
}
