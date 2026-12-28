const ALPHABET: &[u8; 64] = b"ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_";
const SIX: u32 = 0x3F;

fn place_of(character: u8) -> Option<u32> {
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
        let held = group
            .iter()
            .chain(&[0, 0])
            .take(3)
            .fold(0_u32, |held, byte| held << 8 | u32::from(*byte));
        for shift in [18_u32, 12, 6, 0].iter().take(group.len() + 1) {
            let place = usize::try_from(held >> shift & SIX).unwrap_or_default();
            text.push(ALPHABET.get(place).copied().map_or('-', char::from));
        }
    }
    text
}

pub fn decode(text: &str) -> Option<Vec<u8>> {
    let places: Vec<u32> = text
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
        let held = group
            .iter()
            .chain(&[0, 0, 0])
            .take(4)
            .fold(0_u32, |held, place| held << 6 | place);
        bytes.extend(
            held.to_be_bytes()
                .iter()
                .skip(1)
                .take(group.len().saturating_sub(1)),
        );
    }
    Some(bytes)
}

#[cfg(test)]
#[path = "../tests/encoding.test.rs"]
mod tests;
