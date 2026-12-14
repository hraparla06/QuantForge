"""Deterministic, evidence-linked ratios and versioned interpretation."""

from collections import defaultdict
from decimal import Decimal, localcontext
from hashlib import sha256
import json
import re

PERIOD = re.compile(r"^(FY)([0-9]{4})$|^(Q[1-4])-([0-9]{4})$")


def period_key(period):
    if period[:1].isdigit():
        year, month, day = period.split("-")
        return (int(year), int(month), int(day))
    match = PERIOD.fullmatch(period)
    if match is None:
        return (0, 0, 0)
    if match[1]:
        return (int(match[2]), 12, 31)
    return (int(match[4]), int(match[3][1]) * 3, 0)


def citation(event):
    return {key: event["citation"][key] for key in ("id", "start", "end", "text_sha256")}


def score(result, previous=None):
    metrics = defaultdict(list)
    for event in result["events"]:
        if event["kind"] == "fact":
            metrics[event["metric"]].append(event)
    for values in metrics.values():
        values.sort(key=lambda event: period_key(event["period"]), reverse=True)

    def same_period(left, right, allowed_units):
        for numerator in metrics[left]:
            if numerator["unit"] not in allowed_units:
                continue
            for denominator in metrics[right]:
                if (numerator["period"] == denominator["period"]
                        and numerator["unit"] == denominator["unit"]):
                    return numerator, denominator
        return None

    def consecutive(metric, allowed_units, annual=False):
        for i, current in enumerate(metrics[metric]):
            for prior in metrics[metric][i + 1:]:
                comparable = (not annual or current["period"].startswith("FY")
                              and prior["period"].startswith("FY")
                              and int(current["period"][2:]) == int(prior["period"][2:]) + 1)
                if (comparable and period_key(current["period"]) > period_key(prior["period"])
                        and current["unit"] == prior["unit"] and current["unit"] in allowed_units):
                    return current, prior
        return None

    def ratio(pair, subtract=0):
        if pair is None:
            return None
        numerator, denominator = pair
        lhs, rhs = Decimal(numerator["new"]), Decimal(denominator["new"])
        if rhs <= 0:
            return None
        with localcontext() as ctx:
            ctx.prec = 24
            value = format(lhs / rhs - subtract, "f")
        return {"value": value, "citations": [citation(numerator), citation(denominator)]}

    money = {"USD", "USD million", "USD billion"}
    book = metrics["book_value_per_share"]
    price = metrics["price"]
    value_pair = (book[0], price[0]) if book and price else None
    if value_pair and (book[0]["unit"] != "USD per share"
                       or price[0]["unit"] != book[0]["unit"]
                       or period_key(book[0]["period"]) > period_key(price[0]["period"])):
        value_pair = None
    factors = {
        "value": ratio(value_pair),
        "quality": ratio(same_period("net_income", "assets", money)),
        "growth": ratio(consecutive("revenue", money, annual=True), 1),
        "momentum": ratio(consecutive("price", {"USD per share"}), 1),
        "risk": ratio(same_period("debt", "assets", money)),
    }
    bull, bear = [], []
    for event in result["events"]:
        if (event["old"] is None or event["unit"] == "status"
                or event["kind"] not in {"guidance", "earnings", "margin", "debt"}):
            continue
        change = Decimal(event["new"]) - Decimal(event["old"])
        if not change:
            continue
        direction = "rose" if change > 0 else "fell"
        favorable = change < 0 if event["kind"] == "debt" else change > 0
        interpretation = {"kind": "opinion", "text": f"Reported {event['metric']} {direction} in {event['period']}.",
                          "citations": [citation(event)]}
        (bull if favorable else bear).append(interpretation)
    prior = result.get("prior_thesis_sha256")
    changes = []
    if previous is not None:
        for name, current in factors.items():
            before = previous["factors"].get(name)
            before_value = before["value"] if before else None
            current_value = current["value"] if current else None
            if before != current:
                reason = "insufficient_current_evidence" if current is None else (
                    "verified_inputs_changed" if before_value != current_value else "citations_changed")
                changes.append({"factor": name, "previous": before_value, "current": current_value,
                                "citations": current["citations"] if current else [], "reason": reason})
        for key, interpretations in (("bull", bull), ("bear", bear)):
            if previous.get(key, []) != interpretations:
                changes.append({"narrative": key, "reason": "supported_interpretation_changed",
                                "citations": [item for note in interpretations for item in note["citations"]]})
    thesis = {"version": 1, "instrument": result["instrument"], "as_of": result["as_of"],
              "snapshot_sha256": result["snapshot_sha256"], "previous_sha256": prior,
              "factors": factors, "bull": bull, "bear": bear, "changes": changes}
    thesis["sha256"] = sha256(json.dumps(thesis, sort_keys=True, separators=(",", ":"),
                                          ensure_ascii=False).encode()).hexdigest()
    return thesis
