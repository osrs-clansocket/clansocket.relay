use std::rc::Rc;

use js_sys::futures::{JsFuture, spawn_local};
use wasm_bindgen::JsCast;
use web_sys::{Element, HtmlElement, KeyboardEvent, Node};

use crate::clock_adapter::after;
use crate::code_lexer::lexemes;
use crate::element_adapter::{all, data, made, on, one, page, put, set_class, set_text};
use crate::element_builder::Tag;
use crate::panel_state::Panel;

const COPIED_MS: i32 = 1500;
const UNCHOSEN: [&str; 2] = ["json", "text"];

fn language_name(language: &str) -> &str {
    match language {
        "go" => "Go",
        "json" => "Response",
        "node" => "Node.js",
        "python" => "Python",
        "shell" => "Shell",
        "text" => "Text",
        other => other,
    }
}

fn language_of(block: &Element) -> String {
    let held = data(block, "lang");
    if held.is_empty() {
        "text".to_owned()
    } else {
        held
    }
}

fn blocks_of(group: &Element) -> Vec<HtmlElement> {
    all(group, ":scope > pre")
}

fn colour(code: &Element, text: &Node, language: &str) {
    let Some(page) = page() else {
        return;
    };
    let held = text.text_content().unwrap_or_default();
    for lexeme in lexemes(&held, language) {
        let part: Option<Node> = match lexeme.kind {
            None => Some(page.create_text_node(lexeme.text).into()),
            Some(kind) => {
                made(&Tag::cell("span", &format!("tok tok--{kind}"), lexeme.text)).map(Into::into)
            }
        };
        if let Some(part) = part {
            drop(code.insert_before(&part, Some(text)));
        }
    }
    drop(code.remove_child(text));
}

fn highlight(block: &Element) {
    let Some(code) = one::<Element>(block, "code") else {
        return;
    };
    let children = code.child_nodes();
    let texts: Vec<Node> = (0..children.length())
        .filter_map(|index| children.item(index))
        .filter(|node| node.node_type() == Node::TEXT_NODE)
        .collect();
    for text in &texts {
        colour(&code, text, &language_of(block));
    }
}

async fn copy(button: HtmlElement, text: String) {
    let window = web_sys::window().filter(web_sys::Window::is_secure_context);
    let is_copied = match window {
        Some(window) => JsFuture::from(window.navigator().clipboard().write_text(&text))
            .await
            .is_ok(),
        None => false,
    };
    let (told, state) = if is_copied {
        ("Copied", "done")
    } else {
        ("Copy failed", "failed")
    };
    set_text(&button, told);
    put(&button, "data-state", state);
    after(COPIED_MS, move || {
        set_text(&button, "Copy");
        drop(button.remove_attribute("data-state"));
    });
}

fn copy_button(source: &Element, label: &str) -> Option<HtmlElement> {
    let button = made(&Tag::button("code__copy", "Copy").with("aria-label", label))?;
    let source = source.clone();
    let own = button.clone();
    on(&button, "click", move |_| {
        let code = one::<Element>(&source, "code").unwrap_or_else(|| source.clone());
        let text = code.text_content().unwrap_or_default();
        spawn_local(copy(own.clone(), text));
    });
    Some(button)
}

fn decorate(block: &Element) {
    if one::<Element>(block, ".code__copy").is_some() {
        return;
    }
    highlight(block);
    set_class(block, "code__block", true);
    put(block, "tabindex", "0");
    if let Some(button) = copy_button(block, "Copy") {
        drop(block.prepend_with_node_1(&button));
    }
}

fn chosen_of<'held>(held: &'held [String], language: &str) -> Option<&'held String> {
    let asked = held.iter().find(|own| *own == language);
    asked.or_else(|| held.first())
}

fn select(root: &Element, language: &str) {
    for group in all::<Element>(root, "[data-code]") {
        let blocks = blocks_of(&group);
        let held: Vec<String> = blocks.iter().map(|block| language_of(block)).collect();
        let chosen = chosen_of(&held, language);
        for (block, own) in blocks.iter().zip(&held) {
            block.set_hidden(Some(own) != chosen);
        }
        for tab in all::<Element>(&group, "[role=tab]") {
            let is_on = Some(&data(&tab, "lang")) == chosen;
            put(&tab, "aria-selected", &is_on.to_string());
            put(&tab, "tabindex", if is_on { "0" } else { "-1" });
        }
    }
}

fn step_tabs(list: &Element, key: &str) {
    let tabs: Vec<HtmlElement> = all(list, "[role=tab]");
    let step = match key {
        "ArrowRight" => 1,
        "ArrowLeft" => tabs.len().saturating_sub(1),
        _ => return,
    };
    let at = tabs
        .iter()
        .position(|tab| tab.get_attribute("aria-selected").as_deref() == Some("true"))
        .unwrap_or(0);
    if let Some(next) = tabs.iter().cycle().nth(at + step) {
        next.click();
        drop(next.focus());
    }
}

fn tablist(root: &Element, group: &Element, panel: &Rc<Panel>) -> Option<HtmlElement> {
    let tabs = blocks_of(group).into_iter().map(|block| {
        let language = language_of(&block);
        Tag::button("code__tab", language_name(&language))
            .with("role", "tab")
            .with("data-lang", &language)
    });
    let list = Tag::cell("div", "code__tabs", "")
        .with("role", "tablist")
        .with("aria-label", "Language")
        .all(tabs);
    let list = made(&list)?;
    for tab in all::<Element>(&list, "[role=tab]") {
        let (root, panel, language) = (root.clone(), Rc::clone(panel), data(&tab, "lang"));
        on(&tab, "click", move |_| {
            if !UNCHOSEN.contains(&language.as_str()) {
                panel.language.borrow_mut().clone_from(&language);
            }
            select(&root, &language);
        });
    }
    let own = list.clone();
    on(&list, "keydown", move |event| {
        if let Some(pressed) = event.dyn_ref::<KeyboardEvent>() {
            step_tabs(&own, &pressed.key());
        }
    });
    Some(list)
}

pub fn fill(root: &Element, name: &str, value: &str) {
    for slot in all::<Element>(root, &format!("[data-fill=\"{name}\"]")) {
        set_text(&slot, value);
        set_class(&slot, "fill--set", true);
    }
}

pub fn mount_code(root: &Element, panel: &Rc<Panel>) {
    for group in all::<Element>(root, "[data-code]") {
        if one::<Element>(&group, ".code__tabs").is_none()
            && let Some(list) = tablist(root, &group, panel)
        {
            drop(group.prepend_with_node_1(&list));
        }
    }
    for block in all::<Element>(root, "pre[data-lang]") {
        decorate(&block);
    }
    for value in all::<Element>(root, "[data-copy]") {
        let is_done = value
            .next_element_sibling()
            .is_some_and(|next| next.class_list().contains("code__copy"));
        let label = format!("Copy the {}", data(&value, "copy"));
        if let Some(button) = copy_button(&value, &label).filter(|_| !is_done) {
            set_class(&button, "code__copy--inline", true);
            drop(value.after_with_node_1(&button));
        }
    }
    let language = panel.language.borrow().clone();
    select(root, &language);
}
