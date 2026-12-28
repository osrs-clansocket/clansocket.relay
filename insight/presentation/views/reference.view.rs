use std::rc::Rc;

use js_sys::Array;
use web_sys::{
    DomParser, Element, HtmlDetailsElement, HtmlElement, HtmlInputElement, SupportedType,
};

use crate::clock_adapter::after;
use crate::code_view::mount_code;
use crate::element_adapter::{all, bring, on, one, page, set_text};
use crate::element_builder::{Tag, joined};
use crate::http_adapter::{ask, text};
use crate::panel_state::Panel;
use crate::tab_resolver::hash_param;

const REFERENCE: &str = "/assets/protocol.generated.html";
const OPENS_FROM: usize = 3;

async fn reference() -> Option<Array> {
    let read = text(ask(REFERENCE)).await?;
    let parsed = DomParser::new()
        .ok()?
        .parse_from_string(&read, SupportedType::TextHtml)
        .ok()?;
    let parts = all::<Element>(&parsed.document_element()?, "main > :not(h1, .lead)");
    Some(parts.into_iter().collect())
}

fn index(root: &Element, host: &Element) {
    let Some(list) = one::<Element>(root, "[data-api-index]") else {
        return;
    };
    let headings: Vec<Element> = all(host, "h3[data-index]");
    let items = headings.iter().map(|heading| {
        let name = heading.text_content().unwrap_or_default();
        Tag::new("li").add(Tag::button("api__link", &name))
    });
    list.set_inner_html(&joined(items));
    for (link, heading) in all::<Element>(&list, ".api__link").iter().zip(headings) {
        on(link, "click", move |_| bring(&heading));
    }
}

fn search(root: &Element, host: &Element) {
    let Some(input) = one::<HtmlInputElement>(root, "[data-api-search]") else {
        return;
    };
    let count = one::<Element>(root, "[data-api-count]");
    let entries: Vec<HtmlDetailsElement> = all(host, "[data-search]");
    let own = input.clone();
    on(&input, "input", move |_| {
        let needle = own.value().trim().to_lowercase();
        let mut shown = 0_usize;
        for entry in &entries {
            let text = entry.text_content().unwrap_or_default().to_lowercase();
            let is_hit = text.contains(&needle);
            entry.set_hidden(!is_hit);
            entry.set_open(is_hit && needle.chars().count() >= OPENS_FROM);
            shown += usize::from(is_hit);
        }
        if let Some(count) = &count {
            let told = format!("{shown} of {} routes and events", entries.len());
            set_text(count, if needle.is_empty() { "" } else { &told });
        }
    });
}

pub fn reveal_event(root: &Element) {
    let event = hash_param("event").map(|event| format!("event-{event}"));
    let place = event.and_then(|id| page()?.get_element_by_id(&id));
    if let Some(entry) = place.filter(|entry| root.contains(Some(entry))) {
        drop(entry.set_attribute("open", ""));
        after(0, move || bring(&entry));
    }
}

pub async fn mount_reference(root: Element, panel: Rc<Panel>) {
    let Some(host) = one::<HtmlElement>(&root, "[data-contract]") else {
        return;
    };
    let Some(parts) = reference().await else {
        let told = "The API reference is unavailable right now.";
        host.set_inner_html(&Tag::cell("p", "notice", told).to_string());
        return;
    };
    host.replace_children_with_node(&parts);
    mount_code(&host, &panel);
    index(&root, &host);
    search(&root, &host);
    reveal_event(&root);
}
