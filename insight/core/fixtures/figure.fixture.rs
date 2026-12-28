use crate::figure_formatter::Figures;
use crate::figure_types::Language;

struct Plain;

impl Language for Plain {
    fn number(&self, value: f64, fraction: u32) -> String {
        let places = usize::try_from(fraction).unwrap_or_default();
        let text = format!("{value:.places$}");
        text.trim_end_matches('0').trim_end_matches('.').to_owned()
    }

    fn percent(&self, value: f64, fraction: u32) -> String {
        format!("{}%", self.number(value * 100.0, fraction))
    }

    fn moment(&self, at_ms: f64) -> String {
        format!("moment {at_ms}")
    }

    fn short_moment(&self, at_ms: f64) -> String {
        format!("short {at_ms}")
    }

    fn utc_date(&self, at_ms: f64) -> String {
        format!("day {at_ms}")
    }
}

pub fn plain_figures() -> Figures {
    Figures::new(Box::new(Plain))
}
