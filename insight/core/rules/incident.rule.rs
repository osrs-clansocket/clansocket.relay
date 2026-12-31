use crate::json_types::Json;

const RESTART: &str = "restart";
const MS_PER_SECOND: f64 = 1000.0;

pub fn is_restart(incident: &Json) -> bool {
    incident.at("cause").text() == RESTART
}

pub fn seconds_of(incident: &Json, now_ms: f64) -> Option<f64> {
    let start = incident.at("startMs").number().unwrap_or(0.0);
    let end = incident.at("endMs").number().unwrap_or(now_ms);
    (!is_restart(incident)).then_some((end - start) / MS_PER_SECOND)
}

#[cfg(test)]
#[path = "../tests/incident.test.rs"]
mod tests;
