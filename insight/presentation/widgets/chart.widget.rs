use crate::chart_converter::{Chart, HEIGHT, PAD, Point, WIDTH};
use crate::element_builder::Tag;
use crate::figure_formatter::Figures;
use crate::figure_types::Kind;
use crate::json_types::Json;

const MARK: f64 = 14.0;

pub struct Series {
    pub title: &'static str,
    pub key: &'static str,
    pub kind: Kind,
    pub has_peak: bool,
}

fn line(class: &str, across: [&str; 2], down: [f64; 2]) -> Tag {
    let [x1, x2] = across;
    let [y1, y2] = down;
    Tag::new("line")
        .with("class", class)
        .with("x1", x1)
        .with("x2", x2)
        .with("y1", &y1.to_string())
        .with("y2", &y2.to_string())
}

fn head(figures: &Figures, series: &Series, chart: &Chart) -> Tag {
    let told = |value: f64| figures.show(value, series.kind);
    let last = chart.last().map_or_else(|| "-".to_owned(), told);
    let peak = chart
        .peak
        .map(|peak| Tag::cell("span", "chart__peak", &format!("Peak {}", told(peak))));
    let partial = chart.partial().count();
    let down = format!("Steps down in part: {partial}");
    Tag::cell("figcaption", "chart__head", "")
        .add(Tag::cell("span", "card__label", series.title))
        .add(Tag::cell("span", "card__value", &last))
        .all(peak)
        .all((partial > 0).then(|| Tag::cell("span", "chart__peak", &down)))
}

fn plot(series: &Series, chart: &Chart) -> Tag {
    let floor = HEIGHT - PAD;
    let edges = [PAD.to_string(), (WIDTH - PAD).to_string()];
    let runs = chart.segments();
    let lines = runs.iter().map(|run| {
        Tag::new("polyline")
            .with("class", "chart__line")
            .with("points", run)
    });
    let marks = chart.partial().map(|step| {
        let x = chart.across(step.at_ms);
        line("chart__down", [&x, &x], [floor, floor - MARK])
    });
    Tag::new("svg")
        .with("class", "chart__plot")
        .with("role", "img")
        .with(
            "aria-label",
            &format!("{} over the selected range", series.title),
        )
        .with("viewBox", &format!("0 0 {WIDTH} {HEIGHT}"))
        .add(line(
            "chart__axis",
            edges.each_ref().map(String::as_str),
            [floor, floor],
        ))
        .all(lines)
        .all(marks)
}

fn row(figures: &Figures, series: &Series, point: &Point) -> Tag {
    let value = match point.value {
        None => "No data".to_owned(),
        Some(value) if point.is_partial => {
            format!(
                "{}, down part of the step",
                figures.show(value, series.kind)
            )
        }
        Some(value) => figures.show(value, series.kind),
    };
    Tag::new("tr")
        .add(Tag::cell("td", "", &figures.moment(point.at_ms)))
        .add(Tag::cell("td", "num", &value))
}

fn table(figures: &Figures, series: &Series, chart: &Chart) -> Tag {
    let heads = ["Time", "Value"].map(|name| Tag::cell("th", "", name).with("scope", "col"));
    let rows = chart.points.iter().map(|point| row(figures, series, point));
    Tag::cell("details", "chart__data", "")
        .add(Tag::cell("summary", "", "Show the data"))
        .add(
            Tag::new("table")
                .add(Tag::cell("caption", "skip", series.title))
                .add(Tag::new("thead").add(Tag::new("tr").all(heads)))
                .add(Tag::new("tbody").all(rows)),
        )
}

pub fn series_chart(figures: &Figures, history: &Json, series: &Series) -> Tag {
    let chart = Chart::read(history, series.key, series.has_peak);
    let scale = [
        figures.short_moment(chart.from_ms),
        format!("Max {}", figures.show(chart.max(), series.kind)),
        figures.short_moment(chart.to_ms),
    ];
    Tag::cell("figure", "card chart", "")
        .add(head(figures, series, &chart))
        .add(plot(series, &chart))
        .add(
            Tag::cell("div", "chart__scale", "")
                .all(scale.map(|text| Tag::cell("span", "", &text))),
        )
        .add(table(figures, series, &chart))
}

#[cfg(test)]
#[path = "../tests/chart.element.test.rs"]
mod tests;
