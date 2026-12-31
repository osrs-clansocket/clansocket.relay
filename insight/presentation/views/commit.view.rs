use std::rc::Rc;

use js_sys::futures::spawn_local;
use web_sys::{Element, HtmlElement};

use crate::commit_parser::{Change, rows};
use crate::element_adapter::{all, data, mark_current, on, one, put, set_text};
use crate::element_builder::{Tag, joined};
use crate::http_adapter::{ask, json};
use crate::json_types::Json;
use crate::tab_resolver::hash_param;

const LIST: &str = "/v1/commits";
const FORGE: &str = "https://github.com/osrs-clansocket";
const HELD: &str = "data-held";
const NAME_LENGTH: usize = 40;
const SHORT_LENGTH: usize = 7;
const FILES_MOST: usize = 300;
const READ: &str = "data-read";

fn is_commit(name: &str) -> bool {
    name.len() == NAME_LENGTH && name.bytes().all(|byte| byte.is_ascii_hexdigit())
}

fn commit_entry(repository: &str, commit: &Json) -> Tag {
    let sha = commit.at("sha").text();
    let message = commit.at("commit.message").text();
    let (title, body) = message.split_once('\n').unwrap_or((message, ""));
    let date = commit.at("commit.author.date").text();
    let day = date.split('T').next().unwrap_or_default();
    let author = commit.at("commit.author.name").text();
    let short = sha.get(..SHORT_LENGTH).unwrap_or_default();
    let source = format!("{FORGE}/{repository}/commit/{sha}");
    let summary = Tag::new("summary")
        .with("class", "commit__head")
        .add(Tag::cell("span", "commit__title", title))
        .add(
            Tag::cell("span", "commit__meta", &format!("{author}, "))
                .add(Tag::cell("time", "", day).with("datetime", date))
                .text(" ")
                .add(Tag::cell("code", "", short)),
        );
    let body = Some(body.trim())
        .filter(|body| !body.is_empty())
        .map(|body| Tag::cell("p", "commit__body", body));
    Tag::new("details")
        .with("class", "card commit")
        .with("data-commit", sha)
        .add(summary)
        .all(body)
        .add(Tag::new("p").add(Tag::cell("a", "", "Open on GitHub").with("href", &source)))
        .add(
            Tag::cell("p", "commit__meta", "Loading the changed files")
                .with("role", "status")
                .with("data-files-state", ""),
        )
        .add(Tag::new("div").with("data-files", ""))
}

fn file_entry((index, file): (usize, &Json)) -> Tag {
    let count = |name: &str| file.at(name).number().unwrap_or(0.0);
    let name = file.at("filename").text();
    let former = file.at("previous_filename").text();
    let shown = if former.is_empty() {
        name.to_owned()
    } else {
        format!("{former} to {name}")
    };
    let size = format!(
        "{}, {} added, {} removed",
        file.at("status").text(),
        count("additions"),
        count("deletions")
    );
    Tag::new("details")
        .with("class", "commit__file")
        .with("data-file", &index.to_string())
        .add(
            Tag::new("summary")
                .add(Tag::cell("code", "", &shown))
                .text(" ")
                .add(Tag::cell("span", "commit__meta", &size)),
        )
        .add(Tag::new("div").with("data-patch", ""))
}

const fn shape(change: Change) -> (&'static str, &'static str) {
    match change {
        Change::Added => ("patch__row patch__row--added", "+"),
        Change::Removed => ("patch__row patch__row--removed", "-"),
        Change::Kept => ("patch__row", " "),
        Change::Place => ("patch__row patch__row--place", ""),
        Change::Note => ("patch__row patch__row--note", ""),
    }
}

fn patch_table(name: &str, patch: &str) -> Tag {
    if patch.is_empty() {
        return Tag::cell("p", "commit__meta", "No text to show for this file");
    }
    let number = |held: Option<u32>| held.map_or_else(String::new, |held| held.to_string());
    let lines = rows(patch).into_iter().map(|row| {
        let (class, sign) = shape(row.change);
        Tag::new("tr")
            .with("class", class)
            .add(Tag::cell("td", "patch__number", &number(row.before)))
            .add(Tag::cell("td", "patch__number", &number(row.after)))
            .add(Tag::cell("td", "patch__sign", sign))
            .add(Tag::cell("td", "patch__text", row.text))
    });
    let heads = ["Old line", "New line", "Change", "Text"];
    let heads = heads.map(|head| Tag::cell("th", "", head).with("scope", "col"));
    Tag::new("div")
        .with("class", "patch")
        .with("role", "region")
        .with("tabindex", "0")
        .with("aria-label", &format!("Changes of {name}"))
        .add(
            Tag::new("table")
                .add(
                    Tag::new("thead")
                        .with("class", "skip")
                        .add(Tag::new("tr").all(heads)),
                )
                .add(Tag::new("tbody").all(lines)),
        )
}

fn on_first_open(entry: &Element, act: impl Fn(Element) + 'static) {
    let held = entry.clone();
    on(entry, "toggle", move |_| {
        if held.has_attribute("open") && !held.has_attribute(READ) {
            put(&held, READ, "");
            act(held.clone());
        }
    });
}

fn show_files(entry: &Element, commit: Json) {
    let Some(host) = one::<Element>(entry, "[data-files]") else {
        return;
    };
    let files = commit.at("files").list().iter().enumerate();
    host.set_inner_html(&joined(files.map(file_entry)));
    let commit = Rc::new(commit);
    for file in all::<Element>(&host, "[data-file]") {
        let commit = Rc::clone(&commit);
        on_first_open(&file, move |file| {
            let index: Option<usize> = data(&file, "file").parse().ok();
            let held = index.and_then(|index| commit.at("files").list().get(index));
            if let Some(held) = held
                && let Some(host) = one::<Element>(&file, "[data-patch]")
            {
                let table = patch_table(held.at("filename").text(), held.at("patch").text());
                host.set_inner_html(&table.to_string());
            }
        });
    }
}

async fn load_files(repository: String, entry: Element) {
    let commit = data(&entry, "commit");
    let answer = json(ask(&format!("{LIST}/{repository}/{commit}"))).await;
    let Some(state) = one::<HtmlElement>(&entry, "[data-files-state]") else {
        return;
    };
    let Some(commit) = answer else {
        set_text(&state, "Files unavailable: open the commit again to retry");
        drop(entry.remove_attribute(READ));
        return;
    };
    let count = commit.at("files").list().len();
    let told = match count {
        1 => "1 file changed".to_owned(),
        FILES_MOST => format!("First {count} changed files, any others on GitHub"),
        _ => format!("{count} files changed"),
    };
    set_text(&state, &told);
    show_files(&entry, commit);
}

fn chosen(root: &Element) -> Option<String> {
    let links: Vec<Element> = all(root, "[data-repository]");
    let held: Vec<String> = links.iter().map(|link| data(link, "repository")).collect();
    let asked = hash_param("repository").unwrap_or_default();
    let place = held.iter().position(|name| *name == asked).unwrap_or(0);
    mark_current(&links, "true", |index| index == place);
    one::<HtmlElement>(root, "[data-commits-repositories]")?.set_hidden(false);
    held.into_iter().nth(place)
}

pub async fn mount_commits(root: Element) {
    let state = one::<HtmlElement>(&root, "[data-commits-state]");
    let host = one::<Element>(&root, "[data-commits-list]");
    let (Some(state), Some(host), Some(repository)) = (state, host, chosen(&root)) else {
        return;
    };
    if data(&host, "held") == repository {
        return;
    }
    put(&host, HELD, &repository);
    host.set_inner_html("");
    set_text(&state, "Loading the commits");
    state.set_hidden(false);
    let answer = json(ask(&format!("{LIST}/{repository}")))
        .await
        .unwrap_or_default();
    if data(&host, "held") != repository {
        return;
    }
    let listed = answer.list().iter();
    let entries = listed
        .filter(|commit| is_commit(commit.at("sha").text()))
        .map(|commit| commit_entry(&repository, commit));
    host.set_inner_html(&joined(entries));
    let entries: Vec<Element> = all(&host, "[data-commit]");
    if entries.is_empty() {
        set_text(&state, "Commits unavailable right now");
        drop(host.remove_attribute(HELD));
        return;
    }
    state.set_hidden(true);
    for entry in &entries {
        let repository = repository.clone();
        on_first_open(entry, move |entry| {
            spawn_local(load_files(repository.clone(), entry));
        });
    }
}
