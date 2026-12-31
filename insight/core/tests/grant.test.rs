use super::read;
use crate::encoding_converter::encode;

fn grant(told: &str) -> String {
    format!("{}.c2ln", encode(told.as_bytes()))
}

#[test]
fn a_grant_gives_its_four_fields_and_the_bytes_that_were_signed() {
    let told = "iron foundry\nkey\n1000\n2000";
    let read = read(&format!("  {}\n", grant(told)));
    let held = read.map(|grant| {
        (
            grant.clan,
            grant.consumer_key,
            grant.issued_ms.to_string(),
            grant.expires_ms.to_string(),
            grant.signed,
            grant.signature,
        )
    });
    let expected = (
        "iron foundry".to_owned(),
        "key".to_owned(),
        "1000".to_owned(),
        "2000".to_owned(),
        told.as_bytes().to_vec(),
        "c2ln".to_owned(),
    );
    assert_eq!(held, Some(expected));
}

#[test]
fn a_text_that_is_no_grant_is_refused() {
    let unsigned = encode(b"clan\nkey\n1\n2");
    let cases = [
        String::new(),
        "not a grant".to_owned(),
        unsigned.clone(),
        format!("{unsigned}."),
        grant("clan\nkey\n1"),
        grant("clan\nkey\n1\n2\n3"),
        grant("clan\nkey\nsoon\n2"),
    ];
    for text in cases {
        assert!(read(&text).is_none(), "{text}");
    }
}
