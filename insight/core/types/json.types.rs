use std::fmt;

use serde::de::{Deserialize, Deserializer, Error, MapAccess, SeqAccess, Visitor};

const HALF_SPAN: f64 = 4_294_967_296.0;

#[derive(Clone, Debug, Default, PartialEq)]
pub enum Json {
    #[default]
    Nothing,
    Flag(bool),
    Number(f64),
    Text(String),
    List(Vec<Self>),
    Record(Vec<(String, Self)>),
}

impl Json {
    pub fn read(text: &str) -> Option<Self> {
        serde_json::from_str(text).ok()
    }

    pub fn entries(&self) -> &[(String, Self)] {
        match self {
            Self::Record(entries) => entries,
            _ => &[],
        }
    }

    pub fn list(&self) -> &[Self] {
        match self {
            Self::List(items) => items,
            _ => &[],
        }
    }

    pub fn number(&self) -> Option<f64> {
        match self {
            Self::Number(number) => Some(*number),
            _ => None,
        }
    }

    pub fn text(&self) -> &str {
        match self {
            Self::Text(text) => text,
            _ => "",
        }
    }

    pub fn at(&self, path: &str) -> &Self {
        path.split('.').fold(self, |node, key| {
            node.entries()
                .iter()
                .find_map(|(name, value)| (name == key).then_some(value))
                .unwrap_or(&Self::Nothing)
        })
    }
}

fn nearest<E: Error>(number: u64) -> Result<f64, E> {
    let half = |bits: u64| u32::try_from(bits).map(f64::from).map_err(E::custom);
    Ok(half(number >> 32)? * HALF_SPAN + half(number & u64::from(u32::MAX))?)
}

struct Reading;

impl<'de> Visitor<'de> for Reading {
    type Value = Json;

    fn expecting(&self, out: &mut fmt::Formatter<'_>) -> fmt::Result {
        out.write_str("a JSON value")
    }

    fn visit_unit<E>(self) -> Result<Json, E> {
        Ok(Json::Nothing)
    }

    fn visit_bool<E>(self, flag: bool) -> Result<Json, E> {
        Ok(Json::Flag(flag))
    }

    fn visit_f64<E>(self, number: f64) -> Result<Json, E> {
        Ok(Json::Number(number))
    }

    fn visit_u64<E: Error>(self, number: u64) -> Result<Json, E> {
        nearest(number).map(Json::Number)
    }

    fn visit_i64<E: Error>(self, number: i64) -> Result<Json, E> {
        let size: f64 = nearest(number.unsigned_abs())?;
        Ok(Json::Number(if number < 0 { -size } else { size }))
    }

    fn visit_str<E>(self, text: &str) -> Result<Json, E> {
        Ok(Json::Text(text.to_owned()))
    }

    fn visit_seq<A: SeqAccess<'de>>(self, mut held: A) -> Result<Json, A::Error> {
        let mut items = Vec::new();
        while let Some(item) = held.next_element()? {
            items.push(item);
        }
        Ok(Json::List(items))
    }

    fn visit_map<A: MapAccess<'de>>(self, mut held: A) -> Result<Json, A::Error> {
        let mut entries = Vec::new();
        while let Some(entry) = held.next_entry()? {
            entries.push(entry);
        }
        Ok(Json::Record(entries))
    }
}

impl<'de> Deserialize<'de> for Json {
    fn deserialize<D: Deserializer<'de>>(source: D) -> Result<Self, D::Error> {
        source.deserialize_any(Reading)
    }
}

#[cfg(test)]
#[path = "../tests/json.test.rs"]
mod tests;
