use crate::encoding_converter::decode;

pub struct Grant {
    pub clan: String,
    pub consumer_key: String,
    pub issued_ms: f64,
    pub expires_ms: f64,
    pub signed: Vec<u8>,
    pub signature: String,
}

pub fn read(text: &str) -> Option<Grant> {
    let mut parts = text.trim().split('.');
    let signed = decode(parts.next()?)?;
    let signature = parts.next().filter(|part| !part.is_empty())?.to_owned();
    let told = String::from_utf8_lossy(&signed).into_owned();
    let fields: Vec<&str> = told.split('\n').collect();
    let [clan, consumer_key, issued, expires] = fields.as_slice() else {
        return None;
    };
    Some(Grant {
        clan: (*clan).to_owned(),
        consumer_key: (*consumer_key).to_owned(),
        issued_ms: issued.trim().parse().ok()?,
        expires_ms: expires.trim().parse().ok()?,
        signed,
        signature,
    })
}

#[cfg(test)]
#[path = "../tests/grant.test.rs"]
mod tests;
