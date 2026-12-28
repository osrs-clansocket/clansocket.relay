use super::{is_restart, seconds_of};
use crate::json_types::Json;

const VOCABULARY: &str =
    include_str!("../../../relay/core/declarations/vocabulary.declaration.json");

fn incident(text: &str) -> Json {
    Json::read(text).unwrap_or(Json::Nothing)
}

#[test]
fn an_incident_lasts_to_its_end_or_to_now() {
    let ended = incident(r#"{"cause": "slow", "startMs": 1000, "endMs": 31000}"#);
    let open = incident(r#"{"cause": "unreachable", "startMs": 1000}"#);
    assert_eq!(seconds_of(&ended, 91_000.0), Some(30.0));
    assert_eq!(seconds_of(&open, 91_000.0), Some(90.0));
}

#[test]
fn the_word_for_a_restart_stands_in_the_vocabulary_of_the_relay() {
    let vocabulary = incident(VOCABULARY);
    let restarts = vocabulary
        .at("lists")
        .list()
        .iter()
        .filter(|list| list.at("list").text() == "incident")
        .flat_map(|list| list.at("words").list())
        .filter(|word| {
            is_restart(&Json::Record(vec![(
                "cause".to_owned(),
                word.at("word").clone(),
            )]))
        });
    assert_eq!(restarts.count(), 1);
}

#[test]
fn a_restart_has_no_length() {
    let restart = incident(r#"{"cause": "restart", "startMs": 1000, "endMs": 31000}"#);
    assert!(is_restart(&restart));
    assert_eq!(seconds_of(&restart, 91_000.0), None);
}
