use std::rc::Rc;

use js_sys::futures::spawn_local;
use wasm_bindgen::JsValue;
use web_sys::{Element, HtmlElement, HtmlInputElement, HtmlTextAreaElement};

use crate::clock_adapter::now_ms;
use crate::code_view::fill;
use crate::element_adapter::{append, made, on, one, set_class, set_text};
use crate::element_builder::Tag;
use crate::encoding_converter::decode;
use crate::figure_formatter::{Figures, duration};
use crate::grant_rule::{Grant, read};
use crate::http_adapter::{ask, json};
use crate::key_adapter::{TestKey, generate, is_unable, nonce, sign, verify};
use crate::panel_state::Panel;

const MS_PER_SECOND: f64 = 1000.0;
const NO_DATA: &str = "The key or the signature is not valid base64url Ed25519 data.";
const UNSIGNED: &str = "This browser did not sign the nonce.";

#[derive(Clone, Copy, PartialEq, Eq)]
enum Mark {
    Plain,
    Good,
    Bad,
}

fn note(root: &Element, selector: &str, text: &str, mark: Mark) {
    if let Some(place) = one::<HtmlElement>(root, selector) {
        set_text(&place, text);
        place.set_hidden(false);
        set_class(&place, "good", mark == Mark::Good);
        set_class(&place, "bad", mark == Mark::Bad);
    }
}

fn row(list: &Element, term: &str, value: &str, class: &str) {
    for tag in [Tag::cell("dt", "", term), Tag::cell("dd", class, value)] {
        if let Some(part) = made(&tag) {
            append(list, &part);
        }
    }
}

fn fill_key(root: &Element, key: &TestKey) {
    fill(root, "consumerKey", &key.public);
    fill(root, "privateSeed", &key.seed);
    if let Some(out) = one::<HtmlElement>(root, "[data-keygen-out]") {
        out.set_hidden(false);
    }
}

pub fn show_test_key(root: &Element, panel: &Panel) {
    if let Some(key) = panel.key.borrow().as_ref() {
        fill_key(root, key);
    }
}

async fn make_key(root: Element, panel: Rc<Panel>) {
    let told = if let Ok(key) = generate().await {
        fill_key(&root, &key);
        *panel.key.borrow_mut() = Some(key);
        "The examples on this page now carry this public key."
    } else {
        "This browser cannot make Ed25519 keys. Use the commands above on your server."
    };
    note(&root, "[data-keygen-note]", told, Mark::Plain);
}

fn show_grant(out: &Element, figures: &Figures, grant: &Grant) {
    let left = (grant.expires_ms - now_ms()) / MS_PER_SECOND;
    let ends = if left > 0.0 {
        format!("in {}", duration(left))
    } else {
        "expired".to_owned()
    };
    let expires = format!("{}, {ends}", figures.moment(grant.expires_ms));
    row(out, "Clan", &grant.clan, "");
    row(out, "Consumer key", &grant.consumer_key, "key");
    row(out, "Issued", &figures.moment(grant.issued_ms), "");
    row(out, "Expires", &expires, "");
}

async fn grant_standing(grant: &Grant) -> (&'static str, &'static str) {
    let Some(stats) = json(ask("/v1/stats")).await else {
        return ("Not checked: the relay gave no answer. Try again.", "bad");
    };
    let key = decode(stats.at("relay.signingKey").text());
    let Some((key, signature)) = key.zip(decode(&grant.signature)) else {
        return ("Not valid base64url Ed25519 data", "bad");
    };
    match verify(&key, &signature, &grant.signed).await {
        Ok(true) => ("Signed by this relay", "good"),
        Ok(false) => ("Not signed by this relay", "bad"),
        Err(error) if is_unable(&error) => ("This browser cannot check it", "bad"),
        Err(_) => ("Not valid base64url Ed25519 data", "bad"),
    }
}

async fn read_grant(root: Element, panel: Rc<Panel>) {
    let input = one::<HtmlTextAreaElement>(&root, "[data-grant-input]");
    let out = one::<HtmlElement>(&root, "[data-grant-out]");
    let (Some(input), Some(out)) = (input, out) else {
        return;
    };
    out.set_inner_html("");
    out.set_hidden(false);
    let Some(grant) = read(&input.value()) else {
        let told = "This is not a grant. A grant is two base64url parts joined by a dot.";
        row(&out, "Result", told, "bad");
        return;
    };
    show_grant(&out, &panel.figures.borrow(), &grant);
    let (told, class) = grant_standing(&grant).await;
    row(&out, "Signature", told, class);
}

fn proof(root: &Element, name: &str) -> Option<HtmlInputElement> {
    one(root, &format!("[data-proof=\"{name}\"]"))
}

async fn check_proof(root: Element) {
    let value = |name: &str| {
        proof(&root, name).map_or_else(String::new, |input| input.value().trim().to_owned())
    };
    let parts = decode(&value("key")).zip(decode(&value("signature")));
    let (told, mark) = match parts {
        None => (NO_DATA, Mark::Bad),
        Some((key, signature)) => match verify(&key, &signature, value("nonce").as_bytes()).await {
            Ok(true) => ("The signature is valid for this key and nonce.", Mark::Good),
            Ok(false) => (
                "The signature does not match this key and nonce.",
                Mark::Bad,
            ),
            Err(error) if is_unable(&error) => {
                ("This browser cannot check Ed25519 signatures.", Mark::Bad)
            }
            Err(_) => (NO_DATA, Mark::Bad),
        },
    };
    note(&root, "[data-proof-result]", told, mark);
}

async fn signed(key: &TestKey, input: &HtmlInputElement) -> Result<String, JsValue> {
    if input.value().trim().is_empty() {
        input.set_value(&nonce()?);
    }
    sign(key, input.value().trim().as_bytes()).await
}

async fn sign_proof(root: Element, panel: Rc<Panel>) {
    let held = panel.key.borrow().clone();
    let Some(key) = held else {
        let told = "Generate a test key in step 2 first.";
        note(&root, "[data-proof-result]", told, Mark::Plain);
        return;
    };
    let Some(input) = proof(&root, "nonce") else {
        return;
    };
    let Ok(signature) = signed(&key, &input).await else {
        note(&root, "[data-proof-result]", UNSIGNED, Mark::Bad);
        return;
    };
    for (name, value) in [("signature", &signature), ("key", &key.public)] {
        if let Some(place) = proof(&root, name) {
            place.set_value(value);
        }
    }
    check_proof(root).await;
}

pub fn mount_tools(root: &Element, panel: &Rc<Panel>) {
    let click = |selector: &str, act: fn(Element, Rc<Panel>)| {
        if let Some(control) = one::<Element>(root, selector) {
            let (root, panel) = (root.clone(), Rc::clone(panel));
            on(&control, "click", move |_| {
                act(root.clone(), Rc::clone(&panel));
            });
        }
    };
    click("[data-keygen]", |root, panel| {
        spawn_local(make_key(root, panel));
    });
    click("[data-grant-read]", |root, panel| {
        spawn_local(read_grant(root, panel));
    });
    click("[data-proof-check]", |root, _| {
        spawn_local(check_proof(root));
    });
    click("[data-proof-sign]", |root, panel| {
        spawn_local(sign_proof(root, panel));
    });
}
