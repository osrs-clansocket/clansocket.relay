use std::rc::Rc;

use js_sys::futures::spawn_local;
use web_sys::{Element, ScrollBehavior, ScrollToOptions};

use crate::code_view::mount_code;
use crate::commit_view::mount_commits;
use crate::element_adapter::{all, data, mark_current, on, one, put, whole};
use crate::guide_view::mount_guide;
use crate::hint_view::mount_hints;
use crate::history_view::mount_history;
use crate::key_view::{mount_tools, show_test_key};
use crate::overview_view::mount_overview;
use crate::panel_state::Panel;
use crate::reference_view::{mount_reference, reveal_event};
use crate::relay_view::repaint;
use crate::sequence_view::mount_sequences;
use crate::switch_view::mount_streams;
use crate::tab_resolver::{asked, shown};

fn scroll_to_top() {
    if let Some(window) = web_sys::window() {
        let options = ScrollToOptions::new();
        options.set_top(0.0);
        options.set_behavior(ScrollBehavior::Instant);
        window.scroll_to_with_scroll_to_options(&options);
    }
}

fn reveal(root: &Element, name: &str, view: &Element) {
    if shown().is_some_and(|before| before != *view) {
        scroll_to_top();
    }
    let tabs: Vec<Element> = all(root, "[data-tab]");
    let held: Vec<String> = tabs.iter().map(|tab| data(tab, "tab")).collect();
    mark_current(&tabs, "page", |index| {
        held.get(index).is_some_and(|tab| tab == name)
    });
    for section in all::<Element>(root, "[data-view]") {
        drop(section.toggle_attribute_with_force("data-shown", section == *view));
    }
    if let Some(main) = one::<Element>(root, "#panel") {
        put(&main, "data-live", "");
    }
}

fn open_first(name: &str, view: &Element, panel: &Rc<Panel>) {
    mount_tools(view, panel);
    match name {
        "plugin" => mount_streams(view),
        "commits" => spawn_local(mount_commits(view.clone())),
        "api" => spawn_local(mount_reference(view.clone(), Rc::clone(panel))),
        _ => {}
    }
}

fn open(name: &str, view: &Element, panel: &Rc<Panel>) {
    let (own, held) = (view.clone(), Rc::clone(panel));
    match name {
        "traffic" | "health" | "relay" => spawn_local(mount_hints(own, held)),
        "overview" => spawn_local(mount_overview(own, held)),
        "stability" => spawn_local(mount_history(own, held)),
        "api" => reveal_event(view),
        _ => {}
    }
    repaint(view, panel);
    mount_code(view, panel);
    mount_sequences(view);
    mount_guide(view);
    show_test_key(view, panel);
}

fn show(panel: &Rc<Panel>) {
    let Some(root) = whole() else {
        return;
    };
    let name = asked()
        .or_else(|| shown().map(|view| data(&view, "view")))
        .unwrap_or_default();
    let views: Vec<Element> = all(&root, "[data-view]");
    if let Some(view) = views.iter().find(|view| data(view, "view") == name) {
        reveal(&root, &name, view);
        let is_first = panel.opened.borrow_mut().insert(name.clone());
        if is_first {
            open_first(&name, view, panel);
        }
        open(&name, view, panel);
    }
}

pub fn start(panel: &Rc<Panel>) {
    if let Some(window) = web_sys::window() {
        let held = Rc::clone(panel);
        on(&window, "hashchange", move |_| show(&held));
    }
    show(panel);
}
