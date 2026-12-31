use super::{Change, Row, rows};

const PATCH: &str = "@@ -3,3 +3,3 @@ fn main() {\n kept\n-old\n+new\n\n@@ -20 +20,2 @@\n--- a\n+++ b\n+@@ -1 +1 @@\n\\ No newline at end of file";

fn row(change: Change, before: Option<u32>, after: Option<u32>, text: &str) -> Row<'_> {
    Row {
        change,
        before,
        after,
        text,
    }
}

#[test]
fn each_line_carries_its_numbers_and_loses_its_sign() {
    let expected = vec![
        row(Change::Place, None, None, "@@ -3,3 +3,3 @@ fn main() {"),
        row(Change::Kept, Some(3), Some(3), "kept"),
        row(Change::Removed, Some(4), None, "old"),
        row(Change::Added, None, Some(4), "new"),
        row(Change::Kept, Some(5), Some(5), ""),
        row(Change::Place, None, None, "@@ -20 +20,2 @@"),
        row(Change::Removed, Some(20), None, "-- a"),
        row(Change::Added, None, Some(20), "++ b"),
        row(Change::Added, None, Some(21), "@@ -1 +1 @@"),
        row(Change::Note, None, None, "No newline at end of file"),
    ];
    assert_eq!(rows(PATCH), expected);
}

#[test]
fn a_line_that_opens_with_a_wide_letter_keeps_every_letter() {
    let expected = vec![
        row(Change::Place, None, None, "@@ -1 +1 @@"),
        row(Change::Added, None, Some(1), "é→"),
    ];
    assert_eq!(rows("@@ -1 +1 @@\n+é→"), expected);
}

#[test]
fn a_damaged_place_moves_no_number() {
    let read = rows("@@ -1 +1 @@\n a\n@@ -x +9 @@\n b");
    assert_eq!(read.last().and_then(|last| last.after), Some(3));
}
