"""Deterministic research result and independently checked evidence proposals."""

from collections import defaultdict
from datetime import date
import calendar
from decimal import Decimal
from hashlib import sha256
import json
import re

from .documents import IDENT, MAX_DOCUMENTS, instant, normalize_document, rank, sections

EVENTS = "guidance|earnings|margin|debt|dividends?|buybacks?|regulation|fact"
PERIOD = r"(?:FY[0-9]{4}|Q[1-4]-[0-9]{4}|[0-9]{4}-[0-9]{2}-[0-9]{2})"
NUMBER = r"-?[0-9]{1,18}(?:\.[0-9]{1,8})?"
UNIT = r"(?:USD per share|USD million|USD billion|USD|percent|shares|ratio)"
PREFIX = rf"(?P<kind>{EVENTS}) (?P<metric>[a-z][a-z_0-9]{{0,63}}) (?P<period>{PERIOD}) "
CHANGE = re.compile(PREFIX + rf"changed from (?P<old>{NUMBER}) to (?P<new>{NUMBER}) (?P<unit>{UNIT})\.", re.I)
LEVEL = re.compile(PREFIX + rf"was (?P<new>{NUMBER}) (?P<unit>{UNIT})\.", re.I)
RULE = re.compile(rf"(?P<kind>regulation) (?P<metric>[a-z][a-z_0-9]{{0,63}}) "
                  rf"(?P<period>{PERIOD}) is (?P<new>effective|proposed|withdrawn)\.", re.I)
CLAIM_FIELDS = ("kind", "metric", "period", "old", "new", "unit")


def canonical(value):
    return json.dumps(value, ensure_ascii=False, allow_nan=False,
                      sort_keys=True, separators=(",", ":")).encode()


def parse_claim(quote):
    match = CHANGE.fullmatch(quote) or LEVEL.fullmatch(quote) or RULE.fullmatch(quote)
    if match is None:
        return None
    fields = match.groupdict()
    kind = fields["kind"].lower()
    result = {key: fields.get(key) for key in CLAIM_FIELDS}
    result["kind"] = {"dividends": "dividend", "buybacks": "buyback"}.get(kind, kind)
    result["metric"] = result["metric"].lower()
    result["period"] = result["period"].upper()
    if result["unit"] is None:
        result["unit"] = "status"
        result["new"] = result["new"].lower()
    else:
        aliases = {value.lower(): value for value in
                   ("USD", "USD per share", "USD million", "USD billion", "percent", "shares", "ratio")}
        result["unit"] = aliases[result["unit"].lower()]
        for key in ("old", "new"):
            if result[key] is not None:
                number = Decimal(result[key])
                result[key] = "0" if number == 0 else format(number.normalize(), "f")
    try:
        fact_period_end(result["period"])
    except ValueError:
        return None
    return result


def fact_period_end(period):
    if period.startswith("FY"):
        return date(int(period[2:]), 12, 31)
    if period.startswith("Q"):
        month = int(period[1]) * 3
        year = int(period[3:])
        return date(year, month, calendar.monthrange(year, month)[1])
    return date.fromisoformat(period)


def candidates(chunks):
    for chunk in chunks:
        claim = parse_claim(chunk["quote"])
        if claim is not None and not (
                claim["kind"] == "fact" and fact_period_end(claim["period"]) >
                instant(chunk["published_at"]).date()):
            yield dict(claim, id=chunk["id"], start=chunk["start"], end=chunk["end"])


def verify(proposals, selected, eligible, instrument):
    indexed = {(c["id"], c["start"], c["end"]): c for c in selected}
    signatures = defaultdict(set)
    old_values = defaultdict(set)
    for proposal in candidates(eligible):
        key = tuple(proposal[name] for name in ("kind", "metric", "period"))
        signatures[key].add((proposal["new"], proposal["unit"]))
        if proposal["old"] is not None:
            old_values[key].add(proposal["old"])
    results, reasons, seen = [], set(), set()
    for proposal in proposals:
        expected_keys = set(CLAIM_FIELDS) | {"id", "start", "end"}
        if (not isinstance(proposal, dict) or set(proposal) != expected_keys
                or not isinstance(proposal["id"], str)
                or type(proposal["start"]) is not int or type(proposal["end"]) is not int):
            reasons.add("invalid_proposal")
            continue
        citation = indexed.get((proposal["id"], proposal["start"], proposal["end"]))
        expected = None
        if citation:
            proposed = next(candidates([citation]), None)
            if proposed:
                expected = {key: proposed[key] for key in CLAIM_FIELDS}
        if expected is None or any(proposal[key] != value for key, value in expected.items()):
            reasons.add("unsupported_evidence")
            continue
        key = tuple(expected[name] for name in ("kind", "metric", "period"))
        if len(signatures[key]) > 1 or len(old_values[key]) > 1:
            reasons.add("conflicting_evidence")
            continue
        if key not in seen:
            results.append(dict(expected, instrument=instrument, status="verified",
                                uncertainty="source_statement", citation=citation))
            seen.add(key)
    if not results and not reasons:
        reasons.add("insufficient_evidence")
    return results, sorted(reasons)


def snapshot_documents(raw_docs, pinned):
    if (not isinstance(raw_docs, list) or len(raw_docs) > MAX_DOCUMENTS
            or not isinstance(pinned, list) or len(pinned) > MAX_DOCUMENTS
            or any(not isinstance(id_, str) or not IDENT.fullmatch(id_) for id_ in pinned)
            or len(set(pinned)) != len(pinned)):
        raise ValueError("invalid snapshot membership")
    normalized = {}
    for raw in raw_docs:
        doc = normalize_document(raw)
        if doc["id"] in normalized:
            raise ValueError("duplicate document ID")
        normalized[doc["id"]] = doc
    if not set(pinned) <= normalized.keys():
        raise ValueError("snapshot references absent documents")
    return [normalized[id_] for id_ in sorted(pinned)]


def snapshot_digest(docs):
    identities = [{key: doc[key] for key in doc if key != "text"} for doc in docs]
    return sha256(canonical(identities)).hexdigest()


def research(request, proposer=None):
    required = {"version", "instrument", "as_of", "snapshot_ids", "documents",
                "query", "provider", "top_k"}
    if not isinstance(request, dict) or not required <= request.keys() <= required | {
            "model", "model_digest", "previous"}:
        raise ValueError("invalid research request fields")
    instrument, query = request["instrument"], request["query"]
    limit, provider = request["top_k"], request["provider"]
    if (type(request["version"]) is not int or request["version"] != 1
            or not isinstance(instrument, str) or not IDENT.fullmatch(instrument)
            or not isinstance(query, str) or not query.strip() or len(query) > 256
            or type(limit) is not int or not 1 <= limit <= 12
            or provider not in ("fixture", "lexical", "ollama")):
        raise ValueError("invalid research settings")
    at = instant(request["as_of"])
    docs = snapshot_documents(request["documents"], request["snapshot_ids"])
    eligible = sections([doc for doc in docs if doc["instrument"] == instrument
                         and instant(doc["known_at"]) <= at])
    selected = rank(eligible, query, limit)
    provenance = {"requested": provider, "used": provider}
    if provider == "ollama":
        if proposer is None:
            raise ValueError("model proposer unavailable")
        proposals, extra = proposer(selected, request)
        provenance.update(extra)
    else:
        proposals = list(candidates(selected))
    permitted = selected
    if provenance["used"] == "ollama":
        offered = {tuple(item) for item in provenance.get("offered_spans", [])}
        permitted = [chunk for chunk in selected
                     if (chunk["id"], chunk["start"], chunk["end"]) in offered]
    events, reasons = verify(proposals, permitted, eligible, instrument)
    return {"version": 1, "instrument": instrument, "as_of": at.isoformat(),
            "snapshot_sha256": snapshot_digest(docs),
            "query": query, "top_k": limit, "retrieved": selected, "events": events,
            "abstentions": reasons, "provider": provenance}
