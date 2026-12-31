use super::*;

const DECLARATION: &str = include_str!("../../../relay/core/declarations/history.declaration.json");
const PATH: &str = "/v1/totals";

fn json(text: &str) -> Json {
    Json::read(text).unwrap_or_default()
}

fn frame(started: u32, accepted: u32, delivered: u32) -> Json {
    json(&format!(
        r#"{{"relay":{{"startedAtMs":{started},"version":"x"}},
        "totals":{{"eventsAccepted":{accepted},"eventsDelivered":{delivered},"claims":{{"ok":{accepted}}}}},
        "health":{{"duplicates":0,"slowConsumerDrops":0,"dedupRatio":null,"deliveryRatio":1,"fanOutRatio":9}},
        "mix":{{"loot":{accepted}}}}}"#
    ))
}

fn answer(started: u32) -> Json {
    json(&format!(
        r#"{{"schema":1,"sinceMs":5,"startedAtMs":{started},
        "earlier":{{"totals":{{"eventsAccepted":100,"eventsDelivered":50,"claims":{{"ok":1,"timed_out":2}}}},
        "health":{{"duplicates":100}},"mix":{{"chat":100}}}},
        "current":{{"totals":{{"eventsAccepted":10,"eventsDelivered":5}},"health":{{}},"mix":{{"loot":10}}}}}}"#
    ))
}

fn number(told: &Json, path: &str) -> Option<f64> {
    told.at(path).number()
}

#[test]
fn the_earlier_runs_and_the_present_one_are_told_as_one_sum() {
    let mut tally = Tally::read(&answer(20)).unwrap_or_default();
    let told = tally.take(&frame(20, 40, 20));
    let expected = [
        ("sinceMs", 5.0),
        ("totals.eventsAccepted", 140.0),
        ("totals.claims.ok", 41.0),
        ("totals.claims.timed_out", 2.0),
        ("mix.loot", 40.0),
        ("mix.chat", 100.0),
        ("health.duplicates", 100.0),
        ("health.dedupRatio", 100.0 / 240.0),
        ("health.deliveryRatio", 1.0),
        ("health.fanOutRatio", 0.5),
        ("relay.startedAtMs", 20.0),
    ];
    for (path, value) in expected {
        assert_eq!(number(&told, path), Some(value), "{path}");
    }
    assert_eq!(tally.take(&frame(20, 40, 20)), told);
}

#[test]
fn a_run_that_ended_is_added_once_wherever_the_page_met_it() {
    let mut asked_late = Tally::read(&answer(20)).unwrap_or_default();
    let mut stayed = Tally::read(&answer(20)).unwrap_or_default();
    stayed.take(&frame(20, 10, 5));
    for tally in [&mut asked_late, &mut stayed] {
        for _ in 0..2 {
            let told = tally.take(&frame(30, 1, 1));
            assert_eq!(number(&told, "totals.eventsAccepted"), Some(111.0));
        }
    }
}

#[test]
fn a_page_without_the_earlier_runs_tells_the_present_one_since_its_start() {
    let told = Tally::default().take(&frame(20, 40, 20));
    assert_eq!(number(&told, "sinceMs"), Some(20.0));
    assert_eq!(number(&told, "totals.eventsAccepted"), Some(40.0));
    assert!(Tally::read(&json(r#"{"schema":1}"#)).is_none());
}

#[test]
fn a_ratio_over_nothing_has_no_value() {
    let told = Tally::default().take(&frame(20, 0, 0));
    for (name, _, _) in RATIOS {
        assert_eq!(told.at(&format!("health.{name}")), &Json::Nothing, "{name}");
    }
}

#[test]
fn every_field_the_tally_reads_is_declared() {
    let declaration = json(DECLARATION);
    let mut answers = declaration.at("answers").list().iter();
    let found = answers.find(|answer| answer.at("path").text() == PATH);
    let fields = found.map_or_default(|answer| answer.at("fields").list());
    let is_declared = |name: &str| fields.iter().any(|field| field.at("field").text() == name);
    for name in ["sinceMs", "startedAtMs", "earlier", "current"] {
        assert!(is_declared(name), "{name}");
    }
    for section in SECTIONS {
        assert!(is_declared(&format!("earlier.{section}")), "{section}");
        assert!(is_declared(&format!("current.{section}")), "{section}");
    }
    assert!(!is_declared("later"));
}
