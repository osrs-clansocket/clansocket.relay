use web_sys::Element;

use crate::clock_adapter::after;
use crate::element_adapter::{all, append, data, made, on, one, put, set_class};
use crate::element_builder::Tag;

const STEP_MS: i32 = 900;

fn step(figure: Element, run: u32, at: usize) {
    if data(&figure, "run") != run.to_string() {
        return;
    }
    let messages: Vec<Element> = all(&figure, "[data-at]");
    let is_over = at > messages.len();
    set_class(&figure, "seq--playing", !is_over);
    for message in &messages {
        let own = data(message, "at").parse().unwrap_or(usize::MAX);
        set_class(message, "is-on", !is_over && own <= at);
        set_class(message, "is-now", !is_over && own == at);
    }
    if !is_over {
        after(STEP_MS, move || step(figure, run, at + 1));
    }
}

pub fn play(figure: &Element) {
    let run = data(figure, "run").parse().unwrap_or(0_u32).wrapping_add(1);
    put(figure, "data-run", &run.to_string());
    step(figure.clone(), run, 1);
}

pub fn mount_sequences(root: &Element) {
    for figure in all::<Element>(root, "[data-seq]") {
        if one::<Element>(&figure, ".seq__play").is_some() {
            continue;
        }
        let caption = one::<Element>(&figure, "figcaption");
        let control = made(&Tag::button("button seq__play", "Play the steps"));
        if let (Some(caption), Some(control)) = (caption, control) {
            append(&caption, &control);
            on(&control, "click", move |_| play(&figure));
        }
    }
}
