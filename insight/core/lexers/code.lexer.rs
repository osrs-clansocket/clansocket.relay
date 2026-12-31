const HASH_COMMENTS: [&str; 2] = ["shell", "python"];
const KEYWORDS: [&str; 32] = [
    "async", "await", "break", "case", "const", "def", "defer", "elif", "else", "for", "from",
    "func", "if", "import", "in", "let", "nil", "null", "raise", "return", "struct", "switch",
    "throw", "true", "false", "type", "var", "with", "new", "None", "True", "False",
];

#[derive(Debug, PartialEq, Eq)]
pub struct Lexeme<'a> {
    pub text: &'a str,
    pub kind: Option<&'static str>,
}

fn is_letter(byte: u8) -> bool {
    byte.is_ascii_alphabetic() || byte == b'_'
}

fn is_word(byte: u8) -> bool {
    is_letter(byte) || byte.is_ascii_digit()
}

fn starts_word(rest: &str) -> bool {
    rest.bytes().next().is_some_and(is_word)
}

fn comment(rest: &str, is_hashed: bool) -> Option<usize> {
    let opener = if is_hashed { "#" } else { "//" };
    rest.starts_with(opener)
        .then(|| rest.find('\n').unwrap_or(rest.len()))
}

fn double_quoted(body: &str) -> Option<usize> {
    let mut is_escaped = false;
    for (at, byte) in body.bytes().enumerate() {
        match byte {
            b'\n' => return None,
            _ if is_escaped => is_escaped = false,
            b'\\' => is_escaped = true,
            b'"' => return Some(at + 2),
            _ => {}
        }
    }
    None
}

fn quoted(rest: &str) -> Option<usize> {
    let body = rest.get(1..)?;
    match rest.bytes().next()? {
        b'`' => body.find('`').map(|end| end + 2),
        b'\'' => body
            .find(['\'', '\n'])
            .filter(|end| body.as_bytes().get(*end) == Some(&b'\''))
            .map(|end| end + 2),
        b'"' => double_quoted(body),
        _ => None,
    }
}

fn run_of(rest: &str, holds: fn(u8) -> bool) -> usize {
    rest.bytes().take_while(|byte| holds(*byte)).count()
}

fn numeral(rest: &str) -> Option<usize> {
    let digits = |text: &str| run_of(text, |byte| byte.is_ascii_digit());
    let whole = Some(digits(rest)).filter(|length| *length > 0)?;
    let after = rest.get(whole..)?;
    let fraction = after.strip_prefix('.').map_or(0, digits);
    let ended = |end: usize| rest.get(end..).is_some_and(|tail| !starts_word(tail));
    [whole + 1 + fraction, whole]
        .into_iter()
        .skip(usize::from(fraction == 0))
        .find(|end| ended(*end))
}

fn word(rest: &str) -> Option<usize> {
    let length = run_of(rest, is_letter);
    (length > 0 && rest.get(length..).is_some_and(|tail| !starts_word(tail))).then_some(length)
}

fn marked(rest: &str, follows_word: bool, is_hashed: bool) -> Option<(usize, &'static str)> {
    if let Some(end) = comment(rest, is_hashed) {
        return Some((end, "comment"));
    }
    if let Some(end) = quoted(rest) {
        return Some((end, "string"));
    }
    if follows_word {
        return None;
    }
    if let Some(end) = numeral(rest) {
        return Some((end, "number"));
    }
    word(rest)
        .filter(|end| {
            rest.get(..*end)
                .is_some_and(|text| KEYWORDS.contains(&text))
        })
        .map(|end| (end, "keyword"))
}

pub fn lexemes<'a>(text: &'a str, language: &str) -> Vec<Lexeme<'a>> {
    let is_hashed = HASH_COMMENTS.contains(&language);
    let mut found = Vec::new();
    let mut plain_from = 0;
    let mut at = 0;
    let mut before = None;
    let plain = |from: usize, to: usize| {
        text.get(from..to)
            .filter(|held| !held.is_empty())
            .map(|text| Lexeme { text, kind: None })
    };
    while let Some(character) = text.get(at..).and_then(|rest| rest.chars().next()) {
        let rest = text.get(at..).unwrap_or_default();
        let step = match marked(rest, before.is_some_and(is_word), is_hashed) {
            Some((length, kind)) => {
                found.extend(plain(plain_from, at));
                found.extend(rest.get(..length).map(|text| Lexeme {
                    text,
                    kind: Some(kind),
                }));
                plain_from = at + length;
                length
            }
            None => character.len_utf8(),
        };
        at += step.max(1);
        before = text.as_bytes().get(at - 1).copied();
    }
    found.extend(plain(plain_from, text.len()));
    found
}

#[cfg(test)]
#[path = "../tests/code.test.rs"]
mod tests;
