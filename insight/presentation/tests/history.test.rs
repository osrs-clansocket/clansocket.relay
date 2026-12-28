use std::collections::BTreeSet;

use super::SERIES;
use crate::json_types::Json;

const DECLARATION: &str = include_str!("../../../relay/core/declarations/history.declaration.json");
const SOURCES: [&str; 5] = [
    include_str!("../views/history.view.rs"),
    include_str!("../views/overview.view.rs"),
    include_str!("../builders/incident.builder.rs"),
    include_str!("../../core/rules/incident.rule.rs"),
    include_str!("../../core/converters/chart.converter.rs"),
];
const HISTORY: &str = "/v1/history";
const INCIDENTS: &str = "/v1/incidents";
const RECEIVERS: [(&str, &str, &str); 6] = [
    ("history", HISTORY, ""),
    ("span", INCIDENTS, "ranges."),
    ("day", INCIDENTS, "days."),
    ("sample", HISTORY, "samples."),
    ("incidents", INCIDENTS, ""),
    ("incident", INCIDENTS, "incidents."),
];
const CALL: &str = ".at(\"";

fn declared(text: &str) -> BTreeSet<String> {
    let held = Json::read(text).unwrap_or(Json::Nothing);
    let fields = |answer: &Json| -> Vec<String> {
        let path = answer.at("path").text().to_owned();
        let named = answer.at("fields").list().iter();
        named
            .map(|field| format!("{path} {}", field.at("field").text()))
            .collect()
    };
    held.at("answers").list().iter().flat_map(fields).collect()
}

fn joined(source: &str) -> String {
    source.split_whitespace().collect()
}

fn read_by(source: &str) -> Vec<String> {
    let source = joined(source);
    let named = |(receiver, path, prefix): &(&str, &str, &str)| -> Vec<String> {
        let call = format!("{receiver}{CALL}");
        let rests = source.split(call.as_str()).skip(1);
        rests
            .filter_map(|rest| rest.split('"').next())
            .map(|field| format!("{path} {prefix}{field}"))
            .collect()
    };
    RECEIVERS.iter().flat_map(named).collect()
}

fn charted() -> Vec<String> {
    let peaks = SERIES.iter().filter(|series| series.has_peak);
    let peaks = peaks.map(|series| format!("{HISTORY} peaks.{}", series.key));
    let samples = SERIES.iter();
    let samples = samples.map(|series| format!("{HISTORY} samples.{}", series.key));
    peaks.chain(samples).collect()
}

fn undeclared(declaration: &str) -> BTreeSet<String> {
    let declared = declared(declaration);
    let read = SOURCES.iter().flat_map(|source| read_by(source));
    read.chain(charted())
        .filter(|field| !declared.contains(field))
        .collect()
}

#[test]
fn every_field_a_source_reads_belongs_to_a_known_answer() {
    for source in SOURCES {
        let read = read_by(source).len();
        assert_ne!(read, 0);
        assert_eq!(read, joined(source).matches(CALL).count());
    }
}

#[test]
fn every_field_the_page_reads_is_declared_and_a_renamed_one_is_found() {
    assert_eq!(undeclared(DECLARATION), BTreeSet::new());
    for (field, renamed) in [
        ("/v1/incidents days.uptime", "\"days.uptime\""),
        ("/v1/incidents ranges.range", "\"ranges.range\""),
        ("/v1/history samples.bytesIn", "\"samples.bytesIn\""),
        ("/v1/history peaks.latencyMs", "\"peaks.latencyMs\""),
        ("/v1/incidents incidents.cause", "\"incidents.cause\""),
    ] {
        let planted = DECLARATION.replace(renamed, "\"renamed\"");
        let expected = BTreeSet::from([field.to_owned()]);
        assert_eq!(undeclared(&planted), expected, "{field}");
    }
}
