use wasm_bindgen::JsCast;
use wasm_bindgen::closure::Closure;

pub fn now_ms() -> f64 {
    js_sys::Date::now()
}

pub fn after(wait_ms: i32, act: impl FnOnce() + 'static) {
    let held = Closure::once_into_js(act);
    if let Some(window) = web_sys::window() {
        drop(
            window.set_timeout_with_callback_and_timeout_and_arguments_0(
                held.unchecked_ref(),
                wait_ms,
            ),
        );
    }
}

pub fn every(wait_ms: i32, act: impl FnMut() + 'static) {
    let held = Closure::<dyn FnMut()>::new(act).into_js_value();
    if let Some(window) = web_sys::window() {
        drop(
            window.set_interval_with_callback_and_timeout_and_arguments_0(
                held.unchecked_ref(),
                wait_ms,
            ),
        );
    }
}
