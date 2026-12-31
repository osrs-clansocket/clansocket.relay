use super::lexemes;

fn marked(text: &str, language: &str) -> Vec<(String, String)> {
    let found = lexemes(text, language);
    let whole: String = found.iter().map(|lexeme| lexeme.text).collect();
    assert_eq!(whole, text, "every character stays");
    found
        .iter()
        .filter_map(|lexeme| Some((lexeme.kind?.to_owned(), lexeme.text.to_owned())))
        .collect()
}

fn named(cases: &[(&str, &str)]) -> Vec<(String, String)> {
    cases
        .iter()
        .map(|(kind, text)| ((*kind).to_owned(), (*text).to_owned()))
        .collect()
}

#[test]
fn a_line_of_code_gets_its_kinds() {
    let text = "const a1 = await f(\"x\\\"y\", 2.5); // done\nreturn `a\nb`";
    let kinds = [
        ("keyword", "const"),
        ("keyword", "await"),
        ("string", "\"x\\\"y\""),
        ("number", "2.5"),
        ("comment", "// done"),
        ("keyword", "return"),
        ("string", "`a\nb`"),
    ];
    assert_eq!(marked(text, "node"), named(&kinds));
}

#[test]
fn a_hash_opens_a_comment_in_a_shell_alone() {
    let text = "curl x # note";
    assert_eq!(marked(text, "shell"), named(&[("comment", "# note")]));
    assert_eq!(marked(text, "node").len(), 0);
}

#[test]
fn a_word_or_number_inside_a_name_stays_plain() {
    for text in ["forest", "for2", "x2", "2x", "in_place", "éif_"] {
        let found = marked(text, "node");
        assert!(found.is_empty(), "{text}: {found:?}");
    }
}

#[test]
fn an_unclosed_quote_stays_plain() {
    for text in ["\"open\nnext\"", "'open\n'", "`open", "\"a\\"] {
        let found = marked(text, "json");
        assert!(found.iter().all(|(kind, _)| kind != "string"), "{text}");
    }
}
