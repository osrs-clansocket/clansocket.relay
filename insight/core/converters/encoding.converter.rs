const ALPHABET: &[u8; 64] = b"ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_";

fn at(group: &[u8], place: usize) -> u8 {
    group.get(place).copied().unwrap_or(0)
}

fn place_of(character: u8) -> Option<u8> {
    let known = match character {
        b'+' => b'-',
        b'/' => b'_',
        other => other,
    };
    (0..)
        .zip(ALPHABET)
        .find_map(|(place, held)| (*held == known).then_some(place))
}

pub fn encode(bytes: &[u8]) -> String {
    let mut text = String::with_capacity(bytes.len().div_ceil(3) * 4);
    for group in bytes.chunks(3) {
        let (first, second, third) = (at(group, 0), at(group, 1), at(group, 2));
        let places = [
            first >> 2,
            (first & 0x03) << 4 | second >> 4,
            (second & 0x0F) << 2 | third >> 6,
            third & 0x3F,
        ];
        for place in places.iter().take(group.len() + 1) {
            let letter = ALPHABET.get(usize::from(*place));
            text.push(letter.copied().map_or('-', char::from));
        }
    }
    text
}

pub fn decode(text: &str) -> Option<Vec<u8>> {
    let places: Vec<u8> = text
        .trim()
        .trim_end_matches('=')
        .bytes()
        .map(place_of)
        .collect::<Option<_>>()?;
    let mut bytes = Vec::with_capacity(places.len() * 3 / 4);
    for group in places.chunks(4) {
        if group.len() == 1 {
            return None;
        }
        let (second, third) = (at(group, 1), at(group, 2));
        let held = [
            at(group, 0) << 2 | second >> 4,
            second << 4 | third >> 2,
            third << 6 | at(group, 3),
        ];
        bytes.extend(held.iter().take(group.len() - 1));
    }
    Some(bytes)
}

#[cfg(test)]
#[path = "../tests/encoding.test.rs"]
mod tests;
