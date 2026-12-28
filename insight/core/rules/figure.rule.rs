use crate::json_types::Json;

const SECTIONS: [&str; 3] = ["totals", "health", "mix"];
const RATIOS: [(&str, &str, &[&str]); 3] = [
    (
        "dedupRatio",
        "health.duplicates",
        &["totals.eventsAccepted", "health.duplicates"],
    ),
    (
        "deliveryRatio",
        "totals.eventsDelivered",
        &["totals.eventsDelivered", "health.slowConsumerDrops"],
    ),
    (
        "fanOutRatio",
        "totals.eventsDelivered",
        &["totals.eventsAccepted"],
    ),
];

#[derive(Default)]
pub struct Tally {
    since_ms: Option<f64>,
    started_at_ms: Option<f64>,
    earlier: Json,
    current: Json,
}

fn sum(held: &Json, more: &Json) -> Json {
    match (held, more) {
        (Json::Number(a), Json::Number(b)) => Json::Number(a + b),
        (Json::Record(fields), Json::Record(added)) => {
            let mut joined: Vec<(String, Json)> = fields
                .iter()
                .map(|(name, value)| (name.clone(), sum(value, more.at(name))))
                .collect();
            let is_new = |name: &str| fields.iter().all(|(known, _)| known != name);
            joined.extend(added.iter().filter(|(name, _)| is_new(name)).cloned());
            Json::Record(joined)
        }
        (Json::Nothing, only) | (only, _) => only.clone(),
    }
}

fn counted(stats: &Json) -> Json {
    let named = |name: &str| (name.to_owned(), stats.at(name).clone());
    Json::Record(SECTIONS.map(named).to_vec())
}

fn set(record: &mut Json, name: &str, value: Json) {
    if let Json::Record(fields) = record {
        fields.retain(|(known, _)| known != name);
        fields.push((name.to_owned(), value));
    }
}

fn ratio(counts: &Json, over: &str, under: &[&str]) -> Json {
    let whole: f64 = under
        .iter()
        .filter_map(|path| counts.at(path).number())
        .sum();
    let part = counts.at(over).number().filter(|_| whole > 0.0);
    part.map_or(Json::Nothing, |part| Json::Number(part / whole))
}

impl Tally {
    pub fn read(answer: &Json) -> Option<Self> {
        Some(Self {
            since_ms: Some(answer.at("sinceMs").number()?),
            started_at_ms: Some(answer.at("startedAtMs").number()?),
            earlier: answer.at("earlier").clone(),
            current: answer.at("current").clone(),
        })
    }

    pub fn take(&mut self, stats: &Json) -> Json {
        let Some(started) = stats.at("relay.startedAtMs").number() else {
            return stats.clone();
        };
        let current = counted(stats);
        if self.started_at_ms.is_some_and(|held| held < started) {
            self.earlier = sum(&self.earlier, &self.current);
        }
        self.started_at_ms = Some(self.started_at_ms.map_or(started, |held| held.max(started)));
        let since = *self.since_ms.get_or_insert(started);

        let mut counts = sum(&current, &self.earlier);
        self.current = current;
        let ratios = RATIOS.map(|(name, over, under)| (name, ratio(&counts, over, under)));
        let mut health = counts.at("health").clone();
        for (name, value) in ratios {
            set(&mut health, name, value);
        }
        set(&mut counts, "health", health);
        let mut told = stats.clone();
        for name in SECTIONS {
            set(&mut told, name, counts.at(name).clone());
        }
        set(&mut told, "sinceMs", Json::Number(since));
        told
    }
}

#[cfg(test)]
#[path = "../tests/figure.history.test.rs"]
mod tests;
