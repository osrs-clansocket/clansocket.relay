use wasm_bindgen::JsCast;
use web_sys::{EventSource, MessageEvent};

use crate::element_adapter::on;
use crate::json_types::Json;

const STREAM: &str = "/v1/stats/stream";

pub enum News {
    Figures(Json),
    Alive,
    Failed,
}

pub fn connect(told: impl Fn(News) + Clone + 'static) {
    let Ok(source) = EventSource::new(STREAM) else {
        told(News::Failed);
        return;
    };
    let figures = told.clone();
    on(&source, "stats", move |event| {
        let read = event
            .dyn_ref::<MessageEvent>()
            .and_then(|message| message.data().as_string())
            .and_then(|text| Json::read(&text));
        if let Some(stats) = read {
            figures(News::Figures(stats));
        }
    });
    let alive = told.clone();
    on(&source, "alive", move |_| alive(News::Alive));
    on(&source, "error", move |_| told(News::Failed));
}
