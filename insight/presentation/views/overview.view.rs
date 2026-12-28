use std::rc::Rc;

use web_sys::{Element, HtmlElement};

use crate::chart_widget::{Series, series_chart};
use crate::clock_adapter::now_ms;
use crate::element_adapter::{all, one, set_text};
use crate::element_builder::{Tag, joined};
use crate::figure_formatter::Figures;
use crate::figure_types::Kind;
use crate::http_adapter::{ask, json};
use crate::incident_builder::incident_row;
use crate::incident_rule::is_restart;
use crate::json_types::Json;
use crate::panel_state::Panel;

const RECENT: usize = 3;
const RECENT_COLUMNS: u32 = 3;
const TRENDS: [Series; 2] = [
    Series {
        title: "Plugins online, 24 hours",
        key: "plugins",
        kind: Kind::Whole,
        has_peak: true,
    },
    Series {
        title: "Events in, 24 hours",
        key: "eventsIn",
        kind: Kind::Rate,
        has_peak: true,
    },
];

fn set_all(root: &Element, selector: &str, text: &str) {
    for place in all::<Element>(root, selector) {
        set_text(&place, text);
    }
}

fn draw_recent(card: &HtmlElement, list: &[Json], figures: &Figures) {
    let Some(body) = one::<Element>(card, "tbody") else {
        return;
    };
    let now = now_ms();
    let rows = list
        .iter()
        .take(RECENT)
        .map(|incident| incident_row(figures, incident, now, false));
    let none = Tag::empty_row("No incidents recorded", RECENT_COLUMNS);
    let is_empty = list.is_empty();
    body.set_inner_html(&joined(rows.chain(is_empty.then_some(none))));
    card.set_hidden(false);
}

fn draw(root: &Element, figures: &Figures, history: &Json, incidents: &Json) {
    let uptime = figures.told(history.at("uptime"), Some(Kind::Ratio));
    let list = incidents.at("incidents").list();
    let faults = list.iter().filter(|incident| !is_restart(incident)).count();
    set_all(root, "[data-home-uptime]", &uptime);
    set_all(root, "[data-home-uptime-short]", &uptime);
    let count = u32::try_from(faults).map_or(0.0, f64::from);
    set_all(root, "[data-home-incidents]", &figures.number(count));
    if let Some(trends) = one::<HtmlElement>(root, "[data-home-trends]") {
        let charts = TRENDS
            .iter()
            .map(|series| series_chart(figures, history, series));
        trends.set_inner_html(&joined(charts));
        trends.set_hidden(false);
    }
    if let Some(recent) = one::<HtmlElement>(root, "[data-home-recent]") {
        draw_recent(&recent, list, figures);
    }
}

pub async fn mount_overview(root: Element, panel: Rc<Panel>) {
    let asked = [ask("/v1/history?range=24h"), ask("/v1/incidents")];
    let [history, incidents] = asked;
    let history = json(history).await;
    if let (Some(history), Some(incidents)) = (history, json(incidents).await) {
        draw(&root, &panel.figures.borrow(), &history, &incidents);
        return;
    }
    set_all(&root, "[data-home-uptime]", "History unavailable");
    set_all(&root, "[data-home-uptime-short]", "-");
    set_all(&root, "[data-home-incidents]", "-");
    for card in all::<HtmlElement>(&root, "[data-home-trends], [data-home-recent]") {
        card.set_hidden(true);
    }
}
