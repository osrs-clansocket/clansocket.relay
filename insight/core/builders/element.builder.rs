use std::fmt;

pub struct Tag {
    name: &'static str,
    attributes: String,
    inner: String,
}

pub fn escaped(text: &str) -> String {
    let mut out = String::with_capacity(text.len());
    for character in text.chars() {
        match character {
            '&' => out.push_str("&amp;"),
            '<' => out.push_str("&lt;"),
            '>' => out.push_str("&gt;"),
            '"' => out.push_str("&quot;"),
            other => out.push(other),
        }
    }
    out
}

pub fn joined(tags: impl IntoIterator<Item = Tag>) -> String {
    tags.into_iter().map(|tag| tag.to_string()).collect()
}

impl Tag {
    pub fn new(name: &'static str) -> Self {
        Self {
            name,
            attributes: String::new(),
            inner: String::new(),
        }
    }

    pub fn cell(name: &'static str, class: &str, text: &str) -> Self {
        let tag = Self::new(name).text(text);
        if class.is_empty() {
            tag
        } else {
            tag.with("class", class)
        }
    }

    pub fn button(class: &str, text: &str) -> Self {
        Self::cell("button", class, text).with("type", "button")
    }

    pub fn empty_row(text: &str, span: u32) -> Self {
        Self::new("tr").add(Self::cell("td", "empty", text).with("colspan", &span.to_string()))
    }

    pub fn with(mut self, name: &str, value: &str) -> Self {
        for part in [" ", name, "=\"", &escaped(value), "\""] {
            self.attributes.push_str(part);
        }
        self
    }

    pub fn text(mut self, text: &str) -> Self {
        self.inner.push_str(&escaped(text));
        self
    }

    pub fn add(self, child: Self) -> Self {
        self.all([child])
    }

    pub fn all(mut self, children: impl IntoIterator<Item = Self>) -> Self {
        self.inner.push_str(&joined(children));
        self
    }
}

impl fmt::Display for Tag {
    fn fmt(&self, out: &mut fmt::Formatter<'_>) -> fmt::Result {
        let Self {
            name,
            attributes,
            inner,
        } = self;
        write!(out, "<{name}{attributes}>{inner}</{name}>")
    }
}

#[cfg(test)]
#[path = "../tests/element.test.rs"]
mod tests;
