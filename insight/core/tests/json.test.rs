use super::Json;

#[test]
fn a_record_keeps_the_order_it_was_written_in() {
    let read = Json::read(r#"{"zeta": 1, "alpha": {"mid": 2, "beta": 3}}"#);
    let held = read.unwrap_or(Json::Nothing);
    let keys = |json: &Json| -> Vec<String> {
        json.entries().iter().map(|(key, _)| key.clone()).collect()
    };
    assert_eq!(keys(&held), ["zeta", "alpha"]);
    assert_eq!(keys(held.at("alpha")), ["mid", "beta"]);
    assert_eq!(held.at("alpha.beta"), &Json::Number(3.0));
}

#[test]
fn a_path_past_the_record_reads_nothing() {
    let read = Json::read(r#"{"a": {"b": 1}}"#);
    let held = read.unwrap_or(Json::Nothing);
    for path in ["a.c", "a.b.c", "x", ""] {
        assert_eq!(held.at(path), &Json::Nothing, "{path}");
    }
}

#[test]
fn a_whole_number_reads_as_the_nearest_browser_number() {
    let cases = [
        ("0", 0.0),
        ("-7", -7.0),
        ("4294967296", 4_294_967_296.0),
        ("1798442783670", 1_798_442_783_670.0),
        ("9007199254740993", 9_007_199_254_740_992.0),
        ("18446744073709551615", 18_446_744_073_709_551_616.0),
        ("-9223372036854775808", -9_223_372_036_854_775_808.0),
        ("2.5e3", 2_500.0),
    ];
    for (text, number) in cases {
        assert_eq!(Json::read(text), Some(Json::Number(number)), "{text}");
    }
}

#[test]
fn a_broken_text_reads_as_none() {
    for text in ["", "{", "[1,]", "{\"a\": }", "1 2"] {
        assert_eq!(Json::read(text), None, "{text}");
    }
}
