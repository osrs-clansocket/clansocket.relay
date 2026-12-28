use crate::element_builder::Tag;
use crate::figure_formatter::{Figures, duration};
use crate::incident_rule::seconds_of;
use crate::json_types::Json;

pub fn incident_row(figures: &Figures, incident: &Json, now_ms: f64, has_end: bool) -> Tag {
    let start = incident.at("startMs").number().unwrap_or(0.0);
    let end = incident.at("endMs").number();
    let ended = end.map_or_else(|| "Ongoing".to_owned(), |end| figures.moment(end));
    let length = seconds_of(incident, now_ms).map_or_else(|| "-".to_owned(), duration);
    Tag::new("tr")
        .add(Tag::cell("td", "", &figures.moment(start)))
        .all(has_end.then(|| Tag::cell("td", "", &ended)))
        .add(Tag::cell("td", "num", &length))
        .add(Tag::cell(
            "td",
            "",
            &figures.label(incident.at("cause").text()),
        ))
}
