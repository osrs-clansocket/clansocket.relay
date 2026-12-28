use super::{Series, series_chart};
use crate::figure_fixture::plain_figures;
use crate::figure_types::Kind;
use crate::json_types::Json;

const SERIES: Series = Series {
    title: "Plugins online",
    key: "plugins",
    kind: Kind::Whole,
    has_peak: true,
};

fn drawn(text: &str) -> String {
    let history = Json::read(text).unwrap_or(Json::Nothing);
    series_chart(&plain_figures(), &history, &SERIES).to_string()
}

#[test]
fn a_chart_names_its_last_value_its_peak_and_each_step() {
    let markup = drawn(
        r#"{"fromMs": 0, "toMs": 200, "peaks": {"plugins": 8}, "samples": [
            {"t": 0, "n": 2, "nUp": 2, "plugins": 4},
            {"t": 100, "n": 2, "nUp": 0},
            {"t": 200, "n": 2, "nUp": 1, "plugins": 6}]}"#,
    );
    let parts = [
        "<span class=\"card__value\">6</span>",
        "<span class=\"chart__peak\">Peak 8</span>",
        "<span class=\"chart__peak\">Steps down in part: 1</span>",
        "aria-label=\"Plugins online over the selected range\"",
        "viewBox=\"0 0 600 140\"",
        "points=\"4.0,70.0\"",
        "class=\"chart__down\" x1=\"596.0\" x2=\"596.0\" y1=\"136\" y2=\"122\"",
        "<span>short 0</span><span>Max 8</span><span>short 200</span>",
        "<td>moment 100</td><td class=\"num\">No data</td>",
        "<td class=\"num\">6, down part of the step</td>",
    ];
    for part in parts {
        assert!(markup.contains(part), "{part} is absent from {markup}");
    }
}

#[test]
fn an_empty_history_shows_a_hyphen_and_no_line() {
    let markup = drawn("{}");
    assert!(markup.contains("<span class=\"card__value\">-</span>"));
    assert!(!markup.contains("polyline"));
    assert!(!markup.contains("Peak"));
}
