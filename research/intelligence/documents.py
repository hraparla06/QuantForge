"""Normalize permissioned documents and produce citation-addressable sections."""

from datetime import datetime, timezone
from hashlib import sha256
from html.parser import HTMLParser
import re
from urllib.parse import urlsplit

IDENT = re.compile(r"[A-Za-z0-9][A-Za-z0-9:._/-]{0,127}\Z")
INSTANT = re.compile(r"[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(?:\.[0-9]{1,6})?(?:Z|[+-][0-9]{2}:[0-9]{2})\Z")
EXAMPLE_CONTEXT = re.compile(r"\b(hypothetical|illustrative|fictional|example|simulation)\b|not an issuer statement", re.I)
WORD = re.compile(r"[a-z0-9]+")
MAX_CONTENT = 24_000
MAX_DOCUMENTS = 24


def instant(text):
    if not isinstance(text, str) or not INSTANT.fullmatch(text):
        raise ValueError("expected a timezone-aware publication instant")
    value = datetime.fromisoformat(text.replace("Z", "+00:00"))
    if value.tzinfo is None:
        raise ValueError("expected a timezone-aware publication instant")
    return value.astimezone(timezone.utc)


class SectionHTML(HTMLParser):
    BLOCKS = {
        "address", "article", "br", "caption", "div", "h1", "h2", "h3", "h4",
        "li", "p", "section", "table", "td", "th", "tr",
    }
    HIDDEN = {"script", "style", "template", "ix:hidden", "ix:header", "noscript", "blockquote", "q"}
    VOID = {"area", "base", "br", "col", "embed", "hr", "img", "input",
            "link", "meta", "param", "source", "track", "wbr"}

    def __init__(self):
        super().__init__(convert_charrefs=True)
        self.parts = []
        self.hidden = []

    def handle_starttag(self, tag, attrs):
        attributes = dict(attrs)
        style = re.sub(r"\s+", "", attributes.get("style") or "").lower()
        suppressed = (tag in self.HIDDEN or "hidden" in attributes or
                      (attributes.get("aria-hidden") or "").lower() == "true" or
                      "display:none" in style or "visibility:hidden" in style)
        if self.hidden or suppressed:
            if tag not in self.VOID:
                self.hidden.append(tag)
            return
        if tag in self.BLOCKS:
            self.parts.append("\n")

    def handle_endtag(self, tag):
        if self.hidden and self.hidden[-1] == tag:
            self.hidden.pop()
        elif not self.hidden and tag in self.BLOCKS:
            self.parts.append("\n")

    def handle_data(self, data):
        if not self.hidden:
            self.parts.append(data)


def normalize_content(content, format_):
    if not isinstance(content, str) or not content or len(content) > MAX_CONTENT:
        raise ValueError("invalid research document size")
    if format_ == "html":
        parser = SectionHTML()
        parser.feed(content)
        parser.close()
        content = "".join(parser.parts)
    elif format_ != "text":
        raise ValueError("expected plain text or HTML")
    return "\n".join(line for raw in content.splitlines()
                     if (line := " ".join(raw.split())))


def normalize_document(raw):
    required = {"id", "instrument", "url", "accession", "known_at",
                "published_at", "format", "content"}
    if not isinstance(raw, dict) or set(raw) != required:
        raise ValueError("invalid document fields")
    for name in ("id", "instrument"):
        if not isinstance(raw[name], str) or not IDENT.fullmatch(raw[name]):
            raise ValueError("invalid document identity")
    if raw["accession"] is not None and (
            not isinstance(raw["accession"], str) or
            not re.fullmatch(r"[0-9]{10}-[0-9]{2}-[0-9]{6}", raw["accession"])):
        raise ValueError("invalid accession")
    if not isinstance(raw["url"], str) or len(raw["url"]) > 2048 or any(
            value.isspace() or ord(value) < 32 for value in raw["url"]):
        raise ValueError("invalid source URL")
    link = urlsplit(raw["url"])
    if link.scheme not in {"https", "fixture"} or not link.hostname or link.username is not None:
        raise ValueError("invalid source URL")
    known, published = instant(raw["known_at"]), instant(raw["published_at"])
    if known < published:
        raise ValueError("observation precedes publication")
    text = normalize_content(raw["content"], raw["format"])
    return {
        "id": raw["id"], "instrument": raw["instrument"], "url": raw["url"],
        "accession": raw["accession"], "published_at": published.isoformat(),
        "known_at": known.isoformat(), "text": text,
        "source_sha256": sha256(raw["content"].encode()).hexdigest(),
        "text_sha256": sha256(text.encode()).hexdigest(),
    }


def sections(documents):
    output = []
    for doc in documents:
        offset = 0
        prior_is_example = False
        for line in doc["text"].splitlines():
            end = offset + len(line)
            in_example = bool(EXAMPLE_CONTEXT.search(line))
            if len(line) <= 1400 and not prior_is_example and not in_example:
                output.append({
                    "id": doc["id"], "start": offset, "end": end, "quote": line,
                    "url": doc["url"], "accession": doc["accession"],
                    "published_at": doc["published_at"], "known_at": doc["known_at"],
                    "text_sha256": doc["text_sha256"], "source_sha256": doc["source_sha256"],
                })
            offset = end + 1
            prior_is_example = in_example
    return output


def rank(chunks, query, top_k):
    terms = set(WORD.findall(query.casefold()))
    ranked = []
    for chunk in chunks:
        tokens = WORD.findall(chunk["quote"].casefold())
        overlap = terms.intersection(tokens)
        if overlap:
            ranked.append((-len(overlap), chunk["id"], chunk["start"], chunk))
    ranked.sort(key=lambda row: row[:3])
    return [row[-1] for row in ranked[:top_k]]
