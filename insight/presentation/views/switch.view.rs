use std::cell::RefCell;
use std::collections::BTreeSet;
use std::rc::Rc;

use web_sys::{Element, HtmlElement, HtmlInputElement};

use crate::element_adapter::{all, data, on, one, put, set_text};
use crate::element_builder::{Tag, joined};

const ALL: &str = "All";
const STREAM_COLUMNS: u32 = 4;
const EVENT_LINK: &str = "/assets/protocol.generated.html#event-";

struct Filter {
    rows: Vec<HtmlElement>,
    none: HtmlElement,
    input: HtmlInputElement,
    chips: Vec<Element>,
    count: Option<Element>,
    group: RefCell<String>,
}

impl Filter {
    fn show(&self) {
        let group = self.group.borrow();
        let needle = self.input.value().trim().to_lowercase();
        let mut shown = 0_usize;
        for row in &self.rows {
            let is_member = *group == ALL || data(row, "group") == *group;
            let text = row.text_content().unwrap_or_default().to_lowercase();
            let is_hit = is_member && text.contains(&needle);
            row.set_hidden(!is_hit);
            shown += usize::from(is_hit);
        }
        self.none.set_hidden(shown > 0);
        for chip in &self.chips {
            let is_on = data(chip, "group") == *group;
            put(chip, "aria-pressed", &is_on.to_string());
        }
        if let Some(count) = &self.count {
            set_text(count, &format!("{shown} of {} streams", self.rows.len()));
        }
    }
}

fn open_events_here(root: &Element) {
    for link in all::<Element>(root, &format!("a[href^=\"{EVENT_LINK}\"]")) {
        let place = link.get_attribute("href").unwrap_or_default();
        let event = place.trim_start_matches(EVENT_LINK);
        put(&link, "href", &format!("#api?event={event}"));
    }
}

fn filter(root: &Element) -> Option<Filter> {
    let body: Element = one(root, "[data-streams=\"switches\"]")?;
    let input: HtmlInputElement = one(root, "[data-streams-filter]")?;
    let host: Element = one(root, "[data-streams-groups]")?;
    let rows: Vec<HtmlElement> = all(&body, "tr");
    let mut seen = BTreeSet::new();
    let groups: Vec<String> = std::iter::once(ALL.to_owned())
        .chain(rows.iter().map(|row| data(row, "group")))
        .filter(|group| seen.insert(group.clone()))
        .collect();
    let chips = groups
        .iter()
        .map(|group| Tag::button("filter__chip", group).with("data-group", group));
    host.set_inner_html(&joined(chips));
    let none = Tag::empty_row("No stream matches.", STREAM_COLUMNS);
    body.insert_adjacent_html("beforeend", &none.to_string())
        .ok()?;
    Some(Filter {
        rows,
        none: one(&body, "tr:last-child")?,
        input,
        chips: all(&host, ".filter__chip"),
        count: one(root, "[data-streams-count]"),
        group: RefCell::new(ALL.to_owned()),
    })
}

pub fn mount_streams(root: &Element) {
    open_events_here(root);
    let Some(filter) = filter(root).map(Rc::new) else {
        return;
    };
    for chip in &filter.chips {
        let held = Rc::clone(&filter);
        let group = data(chip, "group");
        on(chip, "click", move |_| {
            held.group.borrow_mut().clone_from(&group);
            held.show();
        });
    }
    let held = Rc::clone(&filter);
    on(&filter.input, "input", move |_| held.show());
    filter.show();
}
