#include "quantforge/risk.hpp"

#include <cmath>
#include <iostream>

using quantforge::RiskInput;
using quantforge::calculate_risk;

void expect_near(double actual, double expected) {
    if (!(std::abs(actual - expected) <= 1e-12)) {
        throw std::runtime_error("Expected " + std::to_string(expected) +
                                 ", got " + std::to_string(actual));
    }
}

int main() {
    RiskInput input{{"A"}, {"2026-01-01", "2026-01-02", "2026-01-03"},
                    {{100}, {110}, {110}}, {1}, 0.75};
    const auto one = calculate_risk(input);
    expect_near(one.covariance[0][0], 0.005);
    expect_near(one.annualized_volatility, std::sqrt(1.26));
    expect_near(one.annualized_sharpe.value(), std::sqrt(126));
    expect_near(one.annualized_risk_contributions[0], one.annualized_volatility);

    input.instrument_ids.push_back("B");
    input.prices = {{100, 100}, {110, 100}, {110, 110}};
    input.weights = {0.5, 0.5};
    const auto two = calculate_risk(input);
    expect_near(two.correlation[0][1].value(), -1);
    expect_near(two.covariance[0][1], -0.005);
    expect_near(two.annualized_volatility, 0);
    if (two.annualized_sharpe) {
        throw std::runtime_error("Sharpe should be undefined for a constant portfolio");
    }

    input.instrument_ids.pop_back();
    input.weights = {1};
    input.prices = {{100}, {110}, {99}};
    expect_near(calculate_risk(input).max_drawdown, 0.1);

    input.dates = {"2026-01-01", "2026-01-02", "2026-01-03", "2026-01-04", "2026-01-05"};
    input.prices = {{100}, {100}, {90}, {72}, {50.4}};
    input.confidence = 0.625;
    const auto tail = calculate_risk(input);
    expect_near(tail.historical_var, 0.2);
    expect_near(tail.historical_es, 4.0 / 15);
}
