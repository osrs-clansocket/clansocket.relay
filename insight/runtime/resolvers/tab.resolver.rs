use web_sys::{Element, UrlSearchParams};

use crate::element_adapter::{data, one, page, whole};

const DEFAULT_TAB: &str = "overview";

fn hash() -> (String, String) {
    let held = web_sys::window()
        .and_then(|window| window.location().hash().ok())
        .unwrap_or_default();
    let place = held.trim_start_matches('#');
    let (name, query) = place.split_once('?').unwrap_or((place, ""));
    (name.to_owned(), query.to_owned())
}

pub fn shown() -> Option<Element> {
    one(&whole()?, "[data-shown]")
}

pub fn hash_param(key: &str) -> Option<String> {
    UrlSearchParams::new_with_str(&hash().1).ok()?.get(key)
}

pub fn hash_tail(prefix: &str) -> Option<String> {
    hash().0.strip_prefix(prefix).map(str::to_owned)
}

pub fn asked() -> Option<String> {
    let (name, _) = hash();
    let place = page().and_then(|page| page.get_element_by_id(&name));
    let Some(place) = place.filter(|_| !name.is_empty()) else {
        return Some(DEFAULT_TAB.to_owned());
    };
    match (place.closest("[data-view]").ok().flatten(), shown()) {
        (Some(view), _) => Some(data(&view, "view")),
        (None, None) => Some(DEFAULT_TAB.to_owned()),
        (None, Some(_)) => None,
    }
}
