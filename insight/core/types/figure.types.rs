pub trait Language {
    fn number(&self, value: f64, fraction: u32) -> String;
    fn percent(&self, value: f64, fraction: u32) -> String;
    fn moment(&self, at_ms: f64) -> String;
    fn short_moment(&self, at_ms: f64) -> String;
    fn utc_date(&self, at_ms: f64) -> String;
}

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Kind {
    ByteRate,
    Bytes,
    Count,
    Duration,
    Factor,
    Interval,
    Milliseconds,
    Rate,
    Ratio,
    Time,
    Whole,
    Words,
}

impl Kind {
    pub fn named(name: &str) -> Option<Self> {
        Some(match name {
            "byterate" => Self::ByteRate,
            "bytes" => Self::Bytes,
            "count" => Self::Count,
            "duration" => Self::Duration,
            "factor" => Self::Factor,
            "interval" => Self::Interval,
            "ms" => Self::Milliseconds,
            "rate" => Self::Rate,
            "ratio" => Self::Ratio,
            "time" => Self::Time,
            "words" => Self::Words,
            _ => return None,
        })
    }
}
