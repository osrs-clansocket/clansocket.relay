use web_sys::{Element, HtmlElement};

use crate::element_adapter::{all, data, one, put, set_text};
use crate::element_builder::{Tag, joined};
use crate::figure_formatter::Figures;
use crate::figure_types::Kind;
use crate::json_types::Json;

const FULL_WIDTH: f64 = 100.0;

type Entry<'a> = (&'a str, f64);

fn entries_of(map: &Json) -> Vec<Entry<'_>> {
    map.entries()
        .iter()
        .map(|(key, value)| (key.as_str(), value.number().unwrap_or(0.0)))
        .collect()
}

fn by_count(mut entries: Vec<Entry<'_>>) -> Vec<Entry<'_>> {
    entries.sort_by(|a, b| b.1.total_cmp(&a.1));
    entries
}

fn keeps_layout(host: &Element, entries: &[Entry<'_>]) -> bool {
    let keys: Vec<&str> = entries.iter().map(|(key, _)| *key).collect();
    let layout = format!("{}:{}", keys.len(), keys.join(" "));
    let is_kept = data(host, "layout") == layout;
    put(host, "data-layout", &layout);
    is_kept
}

fn map_texts(figures: &Figures, is_plain: bool, (key, value): Entry<'_>) -> [String; 2] {
    if is_plain {
        [figures.plain_label(key), figures.plain_value(key, value)]
    } else {
        [figures.label(key), figures.number(value)]
    }
}

fn map_row(figures: &Figures, is_plain: bool, entry: Entry<'_>) -> Tag {
    let [name, value] = map_texts(figures, is_plain, entry);
    let head = if is_plain {
        Tag::cell("th", "", &name).with("scope", "row")
    } else {
        Tag::cell("td", "", &name)
    };
    Tag::new("tr")
        .with("data-key", entry.0)
        .add(head)
        .add(Tag::cell("td", "num", &value))
}

fn draw_map(body: &Element, map: &Json, figures: &Figures) {
    let is_plain = body.has_attribute("data-plain");
    let omitted = data(body, "omit");
    let mut held = entries_of(map);
    held.retain(|(key, _)| !omitted.split(' ').any(|word| word == *key));
    let entries = if is_plain { held } else { by_count(held) };
    if keeps_layout(body, &entries) {
        let rows: Vec<Element> = all(body, "tr");
        for (row, entry) in rows.iter().zip(entries) {
            let [name, value] = map_texts(figures, is_plain, entry);
            if let Some(text) = row
                .first_element_child()
                .and_then(|head| head.first_child())
            {
                set_text(&text, &name);
            }
            if let Some(last) = row.last_element_child() {
                set_text(&last, &value);
            }
        }
    } else if entries.is_empty() {
        let told = Some(data(body, "empty")).filter(|text| !text.is_empty());
        let row = Tag::empty_row(told.as_deref().unwrap_or("None yet"), 2);
        body.set_inner_html(&row.to_string());
    } else {
        let rows = entries
            .into_iter()
            .map(|entry| map_row(figures, is_plain, entry));
        body.set_inner_html(&joined(rows));
    }
}

fn mix_item() -> Tag {
    let parts = ["mix__name", "mix__count", "mix__share", "mix__bar"];
    Tag::cell("li", "mix__item", "").all(parts.map(|class| Tag::cell("span", class, "")))
}

fn draw_mix(list: &Element, map: &Json, figures: &Figures) {
    let entries = by_count(entries_of(map));
    let is_kept = keeps_layout(list, &entries);
    if entries.is_empty() {
        list.set_inner_html(&Tag::cell("li", "empty", "None yet").to_string());
        return;
    }
    if !is_kept {
        list.set_inner_html(&joined(entries.iter().map(|_| mix_item())));
    }
    let total: f64 = entries.iter().map(|(_, value)| value).sum();
    let top = entries.first().map_or(0.0, |(_, value)| *value);
    let part = |value: f64, whole: f64| if whole > 0.0 { value / whole } else { 0.0 };
    let items: Vec<Element> = all(list, "li");
    for (item, (key, value)) in items.iter().zip(entries) {
        let texts = [
            (".mix__name", figures.label(key)),
            (".mix__count", figures.number(value)),
            (".mix__share", figures.share(part(value, total))),
        ];
        for (selector, text) in texts {
            if let Some(place) = one::<Element>(item, selector) {
                set_text(&place, &text);
            }
        }
        if let Some(bar) = one::<HtmlElement>(item, ".mix__bar") {
            let width = format!("{}%", part(value, top) * FULL_WIDTH);
            drop(bar.style().set_property("width", &width));
        }
    }
}

pub fn paint(root: &Element, stats: &Json, figures: &Figures) {
    for label in all::<Element>(root, ".card__label") {
        put(&label, "title", &label.text_content().unwrap_or_default());
    }
    if *stats == Json::Nothing {
        return;
    }
    for place in all::<Element>(root, "[data-k]") {
        let kind = Kind::named(&data(&place, "f"));
        set_text(&place, &figures.told(stats.at(&data(&place, "k")), kind));
    }
    for body in all::<Element>(root, "[data-map]") {
        draw_map(&body, stats.at(&data(&body, "map")), figures);
    }
    for list in all::<Element>(root, "[data-mix]") {
        draw_mix(&list, stats.at(&data(&list, "mix")), figures);
    }
}
