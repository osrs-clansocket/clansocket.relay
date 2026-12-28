use std::cell::{Cell, RefCell};
use std::collections::{HashMap, HashSet};
use std::rc::Rc;

use crate::figure_formatter::Figures;
use crate::http_adapter::{ask, json};
use crate::json_types::Json;
use crate::key_adapter::TestKey;
use crate::language_adapter::BrowserLanguage;
use crate::pulse_rule::Pulse;

const PROTOCOL: &str = "/assets/protocol.generated.json";
const FIRST_LANGUAGE: &str = "node";

pub struct Panel {
    pub figures: RefCell<Figures>,
    pub latest: RefCell<Json>,
    pub latest_ms: Cell<f64>,
    pub pulse: RefCell<Pulse>,
    pub flowed: Cell<(Option<f64>, Option<f64>)>,
    pub meanings: RefCell<HashMap<String, String>>,
    pub opened: RefCell<HashSet<String>>,
    pub history_asks: Cell<u32>,
    pub language: RefCell<String>,
    pub key: RefCell<Option<TestKey>>,
    protocol: RefCell<Option<Rc<Json>>>,
}

impl Panel {
    pub fn new() -> Self {
        Self {
            figures: RefCell::new(Figures::new(Box::new(BrowserLanguage::new()))),
            latest: RefCell::new(Json::Nothing),
            latest_ms: Cell::new(0.0),
            pulse: RefCell::default(),
            flowed: Cell::new((None, None)),
            meanings: RefCell::default(),
            opened: RefCell::default(),
            history_asks: Cell::new(0),
            language: RefCell::new(FIRST_LANGUAGE.to_owned()),
            key: RefCell::new(None),
            protocol: RefCell::new(None),
        }
    }

    pub async fn protocol(&self) -> Rc<Json> {
        let held = self.protocol.borrow().clone();
        if let Some(known) = held {
            return known;
        }
        let read = Rc::new(json(ask(PROTOCOL)).await.unwrap_or(Json::Nothing));
        *self.protocol.borrow_mut() = Some(Rc::clone(&read));
        read
    }
}
