#[path = "../../core/converters/chart.converter.rs"]
mod chart_converter;
#[path = "../widgets/chart.widget.rs"]
mod chart_widget;
#[path = "../../runtime/adapters/clock.adapter.rs"]
mod clock_adapter;
#[path = "../../core/lexers/code.lexer.rs"]
mod code_lexer;
#[path = "../views/code.view.rs"]
mod code_view;
#[path = "../../core/parsers/commit.parser.rs"]
mod commit_parser;
#[path = "../views/commit.view.rs"]
mod commit_view;
#[path = "../../runtime/adapters/element.adapter.rs"]
mod element_adapter;
#[path = "../../core/builders/element.builder.rs"]
mod element_builder;
#[path = "../../core/converters/encoding.converter.rs"]
mod encoding_converter;
#[path = "../../runtime/adapters/figure.adapter.rs"]
mod figure_adapter;
#[cfg(test)]
#[path = "../../core/fixtures/figure.fixture.rs"]
mod figure_fixture;
#[path = "../../core/formatters/figure.formatter.rs"]
mod figure_formatter;
#[path = "../../core/rules/figure.rule.rs"]
mod figure_rule;
#[path = "../../core/types/figure.types.rs"]
mod figure_types;
#[path = "../views/figure.view.rs"]
mod figure_view;
#[path = "../views/flow.view.rs"]
mod flow_view;
#[path = "../../core/rules/grant.rule.rs"]
mod grant_rule;
#[path = "../views/guide.view.rs"]
mod guide_view;
#[path = "../views/hint.view.rs"]
mod hint_view;
#[path = "../views/history.view.rs"]
mod history_view;
#[path = "../../runtime/adapters/http.adapter.rs"]
mod http_adapter;
#[path = "../builders/incident.builder.rs"]
mod incident_builder;
#[path = "../../core/rules/incident.rule.rs"]
mod incident_rule;
#[path = "../../core/types/json.types.rs"]
mod json_types;
#[path = "../../runtime/adapters/key.adapter.rs"]
mod key_adapter;
#[path = "../views/key.view.rs"]
mod key_view;
#[path = "../../runtime/adapters/language.adapter.rs"]
mod language_adapter;
#[path = "../views/overview.view.rs"]
mod overview_view;
#[path = "../../runtime/state/panel.state.rs"]
mod panel_state;
#[path = "../../core/rules/pulse.rule.rs"]
mod pulse_rule;
#[path = "../views/reference.view.rs"]
mod reference_view;
#[path = "../views/relay.view.rs"]
mod relay_view;
#[path = "../views/sequence.view.rs"]
mod sequence_view;
#[path = "../views/switch.view.rs"]
mod switch_view;
#[path = "../../runtime/resolvers/tab.resolver.rs"]
mod tab_resolver;
#[path = "../views/tab.view.rs"]
mod tab_view;

use std::rc::Rc;

use js_sys::futures::spawn_local;

use element_adapter::whole;
use figure_formatter::Figures;
use flow_view::watch_flow;
use language_adapter::BrowserLanguage;
use panel_state::Panel;
use relay_view::{repaint, retell, watch};
use tab_view::start;

fn main() {
    let figures = Figures::new(Box::new(BrowserLanguage::new()));
    let panel = Rc::new(Panel::new(figures));
    start(&panel);
    watch_flow();
    watch(&panel);
    let counting = Rc::clone(&panel);
    spawn_local(async move {
        if counting.earlier().await
            && let Some(root) = whole()
        {
            retell(&root, &counting);
        }
    });
    spawn_local(async move {
        let protocol = panel.protocol().await;
        panel.figures.borrow_mut().learn(protocol.at("words"));
        if let Some(root) = whole() {
            repaint(&root, &panel);
        }
    });
}
