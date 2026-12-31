const SILENT_AFTER_MS: f64 = 75_000.0;
const FAILED_AFTER_MS: f64 = 5_000.0;

#[derive(Default)]
pub struct Pulse {
    heard_ms: Option<f64>,
    failed_ms: Option<f64>,
}

impl Pulse {
    pub fn hear(&mut self, now_ms: f64) {
        self.heard_ms = Some(now_ms);
        self.failed_ms = None;
    }

    pub fn fail(&mut self, now_ms: f64) {
        self.failed_ms.get_or_insert(now_ms);
    }

    pub fn is_lost(&self, now_ms: f64) -> bool {
        let passed = |since: Option<f64>, bound: f64| since.is_some_and(|at| now_ms - at >= bound);
        passed(self.heard_ms, SILENT_AFTER_MS) || passed(self.failed_ms, FAILED_AFTER_MS)
    }
}

#[cfg(test)]
#[path = "../tests/pulse.test.rs"]
mod tests;
