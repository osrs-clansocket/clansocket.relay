use super::{Tag, joined};

#[test]
fn text_and_attributes_never_become_markup() {
    let hostile = "<script>\"&'</script>";
    let told = "&lt;script&gt;&quot;&amp;'&lt;/script&gt;";
    let tag = Tag::cell("td", "num", hostile).with("title", hostile);
    assert_eq!(
        tag.to_string(),
        format!("<td class=\"num\" title=\"{told}\">{told}</td>")
    );
}

#[test]
fn children_stand_in_order_and_an_empty_class_is_left_out() {
    let row = Tag::new("tr")
        .add(Tag::cell("th", "", "a"))
        .all(["b", "c"].map(|text| Tag::cell("td", "", text)))
        .text("d");
    assert_eq!(row.to_string(), "<tr><th>a</th><td>b</td><td>c</td>d</tr>");
}

#[test]
fn tags_join_without_a_gap() {
    let rows = [Tag::empty_row("None yet", 2), Tag::button("chip", "All")];
    assert_eq!(
        joined(rows),
        "<tr><td class=\"empty\" colspan=\"2\">None yet</td></tr>\
         <button class=\"chip\" type=\"button\">All</button>"
    );
}
