use super::{decode, encode};

const PUBLISHED: [(&str, &str); 7] = [
    ("", ""),
    ("f", "Zg"),
    ("fo", "Zm8"),
    ("foo", "Zm9v"),
    ("foob", "Zm9vYg"),
    ("fooba", "Zm9vYmE"),
    ("foobar", "Zm9vYmFy"),
];

#[test]
fn the_published_vectors_hold_both_ways() {
    for (plain, coded) in PUBLISHED {
        assert_eq!(encode(plain.as_bytes()), coded);
        assert_eq!(decode(coded).as_deref(), Some(plain.as_bytes()), "{coded}");
    }
}

#[test]
fn both_alphabets_and_padding_are_read() {
    let bytes = [0xFB_u8, 0xEF, 0xFF, 0xFE];
    assert_eq!(encode(&bytes), "--___g");
    for coded in ["--___g", "++///g==", " ++///g \n"] {
        assert_eq!(decode(coded).as_deref(), Some(&bytes[..]), "{coded}");
    }
}

#[test]
fn a_text_outside_the_code_is_refused() {
    for coded in ["Z", "Zm9vY", "Zm 9", "Zm9v!", "é"] {
        assert_eq!(decode(coded), None, "{coded}");
    }
}
