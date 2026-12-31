#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Change {
    Added,
    Removed,
    Kept,
    Place,
    Note,
}

#[derive(Debug, PartialEq, Eq)]
pub struct Row<'a> {
    pub change: Change,
    pub before: Option<u32>,
    pub after: Option<u32>,
    pub text: &'a str,
}

fn start(range: &str, sign: char) -> Option<u32> {
    range.strip_prefix(sign)?.split(',').next()?.parse().ok()
}

fn place(line: &str) -> Option<(u32, u32)> {
    let mut parts = line.strip_prefix("@@ ")?.split(' ');
    Some((start(parts.next()?, '-')?, start(parts.next()?, '+')?))
}

fn counted(number: &mut u32) -> Option<u32> {
    let own = *number;
    *number = own.saturating_add(1);
    Some(own)
}

pub fn rows(patch: &str) -> Vec<Row<'_>> {
    let (mut old, mut new) = (0, 0);
    let read = |line| {
        if let Some((before, after)) = place(line) {
            (old, new) = (before, after);
            return Row {
                change: Change::Place,
                before: None,
                after: None,
                text: line,
            };
        }
        let (change, text) = match line.as_bytes().first() {
            Some(b'+') => (Change::Added, line.get(1..)),
            Some(b'-') => (Change::Removed, line.get(1..)),
            Some(b'\\') => (Change::Note, line.get(2..)),
            _ => (Change::Kept, line.get(1..)),
        };
        let is_old = matches!(change, Change::Removed | Change::Kept);
        let is_new = matches!(change, Change::Added | Change::Kept);
        Row {
            change,
            before: is_old.then(|| counted(&mut old)).flatten(),
            after: is_new.then(|| counted(&mut new)).flatten(),
            text: text.unwrap_or_default(),
        }
    };
    patch.split('\n').map(read).collect()
}

#[cfg(test)]
#[path = "../tests/commit.test.rs"]
mod tests;
