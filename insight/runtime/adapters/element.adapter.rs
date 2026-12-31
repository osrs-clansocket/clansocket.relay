use wasm_bindgen::closure::Closure;
use wasm_bindgen::{JsCast, JsValue};
use web_sys::{
    Document, Element, Event, EventTarget, HtmlElement, Node, ScrollIntoViewOptions,
    ScrollLogicalPosition,
};

use crate::element_builder::Tag;

pub fn page() -> Option<Document> {
    web_sys::window()?.document()
}

pub fn whole() -> Option<Element> {
    page()?.document_element()
}

pub fn one<T: JsCast>(root: &Element, selector: &str) -> Option<T> {
    root.query_selector(selector).ok()??.dyn_into().ok()
}

pub fn all<T: JsCast>(root: &Element, selector: &str) -> Vec<T> {
    let Ok(found) = root.query_selector_all(selector) else {
        return Vec::new();
    };
    (0..found.length())
        .filter_map(|index| found.item(index)?.dyn_into().ok())
        .collect()
}

pub fn data(element: &Element, name: &str) -> String {
    element
        .get_attribute(&format!("data-{name}"))
        .unwrap_or_default()
}

pub fn put(element: &Element, name: &str, value: &str) {
    drop(element.set_attribute(name, value));
}

pub fn set_text(node: &Node, text: &str) {
    if node.text_content().as_deref() != Some(text) {
        node.set_text_content(Some(text));
    }
}

pub fn set_class(element: &Element, class: &str, is_on: bool) {
    drop(element.class_list().toggle_with_force(class, is_on));
}

pub fn made(tag: &Tag) -> Option<HtmlElement> {
    let holder = page()?.create_element("div").ok()?;
    holder.set_inner_html(&tag.to_string());
    holder.first_element_child()?.dyn_into().ok()
}

pub fn append(parent: &Element, child: &Node) {
    drop(parent.append_child(child));
}

pub fn on(target: &EventTarget, event: &str, act: impl FnMut(Event) + 'static) {
    let held: JsValue = Closure::<dyn FnMut(Event)>::new(act).into_js_value();
    drop(target.add_event_listener_with_callback(event, held.unchecked_ref()));
}

pub fn mark_current(elements: &[Element], value: &str, is_current: impl Fn(usize) -> bool) {
    for (index, element) in elements.iter().enumerate() {
        if is_current(index) {
            put(element, "aria-current", value);
        } else {
            drop(element.remove_attribute("aria-current"));
        }
    }
}

pub fn bring(element: &Element) {
    let options = ScrollIntoViewOptions::new();
    options.set_block(ScrollLogicalPosition::Start);
    element.scroll_into_view_with_scroll_into_view_options(&options);
}
