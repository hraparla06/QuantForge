"""Explicit discounted free cash flow and two-dimensional sensitivity."""

import math

from .allocation import number, vector


def dcf(request):
    required = {"revenue", "growth", "fcf_margin", "discount_rate", "terminal_growth", "net_debt", "shares"}
    if not isinstance(request, dict) or not required <= request.keys() <= required | {
            "sensitivity_discount_rates", "sensitivity_terminal_growth"}:
        raise ValueError("invalid DCF request fields")
    if not isinstance(request["growth"], list) or not 1 <= len(request["growth"]) <= 50:
        raise ValueError("expected 1–50 explicitly modeled years")
    n = len(request["growth"])
    revenue = number(request["revenue"], 1e-8, 1e15)
    debt = number(request["net_debt"], -1e15, 1e15)
    shares = number(request["shares"], 1e-8, 1e15)
    discount = number(request["discount_rate"], 0.0001, 1)
    terminal = number(request["terminal_growth"], -0.99, 1)
    growth = vector(request["growth"], n, -0.99, 1)
    margins = vector(request["fcf_margin"], n, -1, 1)
    if terminal >= discount:
        raise ValueError("terminal growth must be below the discount rate")
    flows, forecast = [], []
    for year, (change, margin) in enumerate(zip(growth, margins), 1):
        revenue *= 1 + change
        flows.append(revenue * margin)
        forecast.append({"year": year, "revenue": revenue, "fcf": flows[-1]})

    def value(rate, stable_growth):
        pv = math.fsum(flow / (1 + rate) ** year for year, flow in enumerate(flows, 1))
        pv_terminal = flows[-1] * (1 + stable_growth) / (rate - stable_growth) / (1 + rate) ** n
        enterprise = pv + pv_terminal
        return enterprise, pv_terminal, (enterprise - debt) / shares

    def axis(key, default, low):
        values = request.get(key, [default])
        if not isinstance(values, list) or not 1 <= len(values) <= 16:
            raise ValueError("invalid sensitivity axis")
        return vector(values, len(values), low, 1)

    rates = axis("sensitivity_discount_rates", discount, 0.0001)
    terminal_rates = axis("sensitivity_terminal_growth", terminal, -0.99)
    enterprise, pv_terminal, equity_per_share = value(discount, terminal)
    return {"version": 1, "model": "free-cash-flow-to-firm-v1", "forecast": forecast,
            "enterprise_value": enterprise, "pv_terminal": pv_terminal,
            "equity_value": enterprise - debt, "equity_per_share": equity_per_share,
            "sensitivity": [{"discount_rate": rate, "cells": [
                {"terminal_growth": g, "equity_per_share": value(rate, g)[2] if g < rate else None}
                for g in terminal_rates]} for rate in rates]}
