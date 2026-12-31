use crate::figure_fixture::plain_figures;
use crate::figure_formatter::duration;
use crate::figure_types::Kind;
use crate::json_types::Json;

fn json(text: &str) -> Json {
    Json::read(text).unwrap_or(Json::Nothing)
}

#[test]
fn a_duration_names_its_two_largest_units() {
    let cases = [
        (-3.0, "0s"),
        (59.9, "59s"),
        (60.0, "1m 0s"),
        (3_725.0, "1h 2m"),
        (86_400.0, "1d 0h"),
        (190_800.0, "2d 5h"),
    ];
    for (seconds, told) in cases {
        assert_eq!(duration(seconds), told, "{seconds}");
    }
}

#[test]
fn each_kind_shows_its_unit() {
    let figures = plain_figures();
    let cases = [
        (Kind::Bytes, 999.0, "999 B"),
        (Kind::Bytes, 1_000.0, "1 kB"),
        (Kind::Bytes, 65_536.0, "65.5 kB"),
        (Kind::Bytes, 2e18, "2000 PB"),
        (Kind::ByteRate, 1_500.0, "1.5 kB/s"),
        (Kind::Count, 12.0, "12"),
        (Kind::Factor, 1.25, "1.2x"),
        (Kind::Milliseconds, 2.54, "2.5 ms"),
        (Kind::Rate, 10.0, "10/s"),
        (Kind::Ratio, 0.999_12, "99.91%"),
        (Kind::Whole, 2.5, "3"),
        (Kind::Words, 1.0, "1 second"),
        (Kind::Words, 120.0, "2 minutes"),
        (Kind::Words, 90.0, "90 seconds"),
        (Kind::Words, 15_552_000.0, "180 days"),
        (Kind::Interval, 0.1, "10 seconds"),
        (Kind::Interval, 0.0, "-"),
        (Kind::Time, 5.0, "moment 5"),
        (Kind::Time, 0.0, "-"),
    ];
    for (kind, value, told) in cases {
        assert_eq!(figures.show(value, kind), told, "{kind:?} of {value}");
    }
}

#[test]
fn a_rate_below_one_a_second_never_reads_as_zero() {
    let figures = plain_figures();
    let cases = [
        (0.0, "0/s"),
        (0.1, "0.1/s"),
        (1.0 / 3.0, "1 per 3 seconds"),
        (1.0 / 30.0, "1 per 30 seconds"),
        (1.0 / 120.0, "1 per 2 minutes"),
        (0.021, "0.021/s"),
        (12.34, "12.3/s"),
    ];
    for (value, told) in cases {
        assert_eq!(figures.show(value, Kind::Rate), told, "{value}");
    }
}

#[test]
fn a_rounded_portion_hides_no_failure_and_no_occurrence() {
    let figures = plain_figures();
    let cases = [
        (1.0, "100%"),
        (0.999_999, ">99.99%"),
        (0.999_9, "99.99%"),
        (0.000_001, "<0.01%"),
        (0.0, "0%"),
    ];
    for (value, told) in cases {
        assert_eq!(figures.show(value, Kind::Ratio), told, "{value}");
    }
    let shares = [1.0, 0.999_9, 0.5, 0.000_1, 0.0].map(|value| figures.share(value));
    assert_eq!(shares, ["100%", ">99.9%", "50%", "<0.1%", "0%"]);
}

#[test]
fn a_missing_or_empty_value_shows_a_hyphen() {
    let figures = plain_figures();
    let stats = json(r#"{"none": null, "empty": "", "name": "dev", "count": 7, "on": true}"#);
    let told = |key: &str| figures.told(stats.at(key), Some(Kind::Count));
    let shown = ["none", "empty", "absent", "name", "count", "on"].map(told);
    assert_eq!(shown, ["-", "-", "-", "dev", "7", "true"]);
}

#[test]
fn a_label_is_its_learned_text_and_its_spaced_key_before_that() {
    let mut figures = plain_figures();
    assert_eq!(figures.label("pong_timeout"), "Pong timeout");
    figures.learn(&json(
        r#"[{"words": [{"word": "pong_timeout", "text": "Ping not answered"}]},
            {"words": [{"word": "restart", "text": "Restarted"}]}]"#,
    ));
    figures.learn(&Json::Nothing);
    assert_eq!(figures.label("pong_timeout"), "Ping not answered");
    assert_eq!(figures.label("restart"), "Restarted");
    assert_eq!(figures.label("eventsIn"), "Events in");
}

#[test]
fn a_limit_loses_its_unit_from_the_name_and_shows_it_beside_the_value() {
    let figures = plain_figures();
    let shown = |key: &str, value: f64| (figures.plain_label(key), figures.plain_value(key, value));
    let named = |name: &str, value: &str| (name.to_owned(), value.to_owned());
    assert_eq!(
        shown("identityFreshSeconds", 600.0),
        named("Identity fresh", "10m 0s")
    );
    assert_eq!(shown("frameBytesMax", 65_536.0), named("Frame", "65.5 kB"));
    assert_eq!(shown("unauthedPerSecond", 10.0), named("Unauthed", "10/s"));
    assert_eq!(shown("authedBurst", 500.0), named("Authed burst", "500"));
}

#[test]
fn a_day_is_named_in_utc() {
    assert_eq!(plain_figures().utc_day(0.0), "day 0 UTC");
}
