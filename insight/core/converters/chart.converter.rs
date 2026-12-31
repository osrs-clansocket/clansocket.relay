use crate::json_types::Json;

pub const WIDTH: f64 = 600.0;
pub const HEIGHT: f64 = 140.0;
pub const PAD: f64 = 4.0;
const FLOOR: f64 = 1e-9;

pub struct Point {
    pub at_ms: f64,
    pub value: Option<f64>,
    pub is_partial: bool,
}

pub struct Chart {
    pub from_ms: f64,
    pub to_ms: f64,
    pub peak: Option<f64>,
    pub points: Vec<Point>,
}

fn point(sample: &Json, key: &str) -> Point {
    let up = sample.at("nUp").number().unwrap_or(0.0);
    let all = sample.at("n").number().unwrap_or(0.0);
    Point {
        at_ms: sample.at("t").number().unwrap_or(0.0),
        value: sample.at(key).number().filter(|_| up > 0.0),
        is_partial: up > 0.0 && up < all,
    }
}

impl Chart {
    pub fn read(history: &Json, key: &str, has_peak: bool) -> Self {
        let peak = history.at("peaks").at(key).number();
        Self {
            from_ms: history.at("fromMs").number().unwrap_or(0.0),
            to_ms: history.at("toMs").number().unwrap_or(0.0),
            peak: peak.filter(|_| has_peak),
            points: history
                .at("samples")
                .list()
                .iter()
                .map(|sample| point(sample, key))
                .collect(),
        }
    }

    pub fn max(&self) -> f64 {
        self.points
            .iter()
            .filter_map(|point| point.value)
            .chain(self.peak)
            .fold(FLOOR, f64::max)
    }

    pub fn last(&self) -> Option<f64> {
        self.points.iter().rev().find_map(|point| point.value)
    }

    pub fn partial(&self) -> impl Iterator<Item = &Point> {
        self.points.iter().filter(|point| point.is_partial)
    }

    pub fn across(&self, at_ms: f64) -> String {
        let span = (self.to_ms - self.from_ms).max(1.0);
        let x = PAD + (at_ms - self.from_ms) / span * (WIDTH - 2.0 * PAD);
        format!("{x:.1}")
    }

    pub fn segments(&self) -> Vec<String> {
        let max = self.max();
        self.points
            .split(|point| point.value.is_none())
            .filter(|run| !run.is_empty())
            .map(|run| {
                let places: Vec<String> = run
                    .iter()
                    .filter_map(|point| {
                        let y = HEIGHT - PAD - point.value? / max * (HEIGHT - 2.0 * PAD);
                        Some(format!("{},{y:.1}", self.across(point.at_ms)))
                    })
                    .collect();
                places.join(" ")
            })
            .collect()
    }
}

#[cfg(test)]
#[path = "../tests/chart.test.rs"]
mod tests;
