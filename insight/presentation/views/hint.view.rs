use std::rc::Rc;

use web_sys::Element;

use crate::element_adapter::{all, append, data, made, one};
use crate::element_builder::Tag;
use crate::panel_state::Panel;

const HINT: &str = ".card__hint";

fn hint_tag(text: &str) -> Tag {
    let mut letters = text.chars();
    let first: String = letters
        .next()
        .into_iter()
        .flat_map(char::to_uppercase)
        .collect();
    Tag::cell(
        "span",
        "card__hint",
        &format!("{first}{}.", letters.as_str()),
    )
}

fn meaning(panel: &Panel, key: &str) -> Option<String> {
    let known = panel.meanings.borrow().get(key).cloned();
    known.filter(|text| !text.is_empty())
}

fn hint_in(place: &Element, panel: &Panel, key: &str) {
    if one::<Element>(place, HINT).is_some() {
        return;
    }
    if let Some(hint) = meaning(panel, key).and_then(|text| made(&hint_tag(&text))) {
        append(place, &hint);
    }
}

fn hint_cards(root: &Element, panel: &Panel) {
    for value in all::<Element>(root, ".card__value") {
        let own = data(&value, "k");
        let key = if own.is_empty() {
            one::<Element>(&value, "[data-k]").map_or(own, |inner| data(&inner, "k"))
        } else {
            own
        };
        if let Ok(Some(card)) = value.closest(".card") {
            hint_in(&card, panel, &key);
        }
    }
}

fn hint_rows(root: &Element, panel: &Panel) {
    for cell in all::<Element>(root, "tr > td[data-k], tr > td > [data-k]") {
        if matches!(cell.closest(".facts"), Ok(Some(_))) {
            continue;
        }
        let row = cell.closest("tr").ok().flatten();
        if let Some(head) = row.and_then(|row| one::<Element>(&row, "th")) {
            hint_in(&head, panel, &data(&cell, "k"));
        }
    }
}

fn hint_tables(root: &Element, panel: &Panel) {
    for body in all::<Element>(root, "tbody[data-map]:not([data-bare])") {
        let card = body.closest(".card").ok().flatten();
        let Some(heading) = card.and_then(|card| one::<Element>(&card, "h3")) else {
            continue;
        };
        let is_told = heading
            .next_element_sibling()
            .is_some_and(|next| next.class_list().contains("card__hint"));
        let text = meaning(panel, &data(&body, "map")).filter(|_| !is_told);
        if let Some(hint) = text.and_then(|text| made(&hint_tag(&text))) {
            drop(heading.after_with_node_1(&hint));
        }
    }
}

pub fn hint_map_rows(root: &Element, panel: &Panel) {
    if panel.meanings.borrow().is_empty() {
        return;
    }
    for body in all::<Element>(root, "tbody[data-map][data-plain]") {
        let prefix = data(&body, "map");
        for row in all::<Element>(&body, "tr[data-key]") {
            if let Some(head) = one::<Element>(&row, "th[scope=row]") {
                hint_in(&head, panel, &format!("{prefix}.{}", data(&row, "key")));
            }
        }
    }
}

pub async fn mount_hints(root: Element, panel: Rc<Panel>) {
    let protocol = panel.protocol().await;
    let told = protocol.at("stats").list().iter().map(|entry| {
        (
            entry.at("field").text().to_owned(),
            entry.at("meaning").text().to_owned(),
        )
    });
    *panel.meanings.borrow_mut() = told.collect();
    hint_cards(&root, &panel);
    hint_rows(&root, &panel);
    hint_tables(&root, &panel);
    hint_map_rows(&root, &panel);
}
