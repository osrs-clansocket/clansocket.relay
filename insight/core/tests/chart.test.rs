use super::Chart;
use crate::json_types::Json;

const HISTORY: &str = r#"{
    "fromMs": 0, "toMs": 400, "peaks": {"plugins": 20},
    "samples": [
        {"t": 0, "n": 6, "nUp": 6, "plugins": 0},
        {"t": 100, "n": 6, "nUp": 6, "plugins": 10},
        {"t": 200, "n": 6, "nUp": 0, "plugins": 5},
        {"t": 300, "n": 6, "nUp": 2, "plugins": 20},
        {"t": 400, "n": 6, "nUp": 6}
    ]
}"#;

fn chart(key: &str, has_peak: bool) -> Chart {
    let history = Json::read(HISTORY).unwrap_or(Json::Nothing);
    Chart::read(&history, key, has_peak)
}

#[test]
fn a_line_breaks_where_the_relay_was_down() {
    assert_eq!(
        chart("plugins", true).segments(),
        ["4.0,136.0 152.0,70.0", "448.0,4.0"]
    );
}

#[test]
fn a_step_that_was_up_in_part_is_marked_and_keeps_its_value() {
    let read = chart("plugins", true);
    let marked: Vec<String> = read.partial().map(|step| read.across(step.at_ms)).collect();
    assert_eq!(marked, ["448.0"]);
    assert_eq!(read.last(), Some(20.0));
}

#[test]
fn the_peak_raises_the_scale_only_where_it_is_shown() {
    let history = Json::read(r#"{"peaks": {"a": 9}, "samples": [{"nUp": 1, "n": 1, "a": 3}]}"#);
    let history = history.unwrap_or(Json::Nothing);
    let max = |has_peak| Chart::read(&history, "a", has_peak).max();
    assert!((max(true) - 9.0).abs() < f64::EPSILON);
    assert!((max(false) - 3.0).abs() < f64::EPSILON);
}

#[test]
fn an_empty_history_draws_nothing() {
    let read = Chart::read(&Json::Nothing, "plugins", true);
    assert_eq!(read.segments().len(), 0);
    assert_eq!(read.last(), None);
    assert!(read.max() > 0.0);
    assert_eq!(read.across(0.0), "4.0");
}
