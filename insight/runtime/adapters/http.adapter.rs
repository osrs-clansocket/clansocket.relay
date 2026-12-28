use js_sys::Promise;
use js_sys::futures::JsFuture;
use wasm_bindgen::JsCast;
use web_sys::{AbortSignal, RequestInit, Response};

use crate::json_types::Json;

const PATIENCE_MS: u32 = 15_000;

pub fn ask(url: &str) -> Option<Promise> {
    let request = RequestInit::new();
    request.set_signal(Some(&AbortSignal::timeout_with_u32(PATIENCE_MS)));
    Some(web_sys::window()?.fetch_with_str_and_init(url, &request))
}

pub async fn text(asked: Option<Promise>) -> Option<String> {
    let response: Response = JsFuture::from(asked?).await.ok()?.dyn_into().ok()?;
    if !response.ok() {
        return None;
    }
    JsFuture::from(response.text().ok()?)
        .await
        .ok()?
        .as_string()
}

pub async fn json(asked: Option<Promise>) -> Option<Json> {
    Json::read(&text(asked).await?)
}
