#pragma once

#include <cstdint>
#include <optional>

namespace quantforge {

struct EuropeanOption {
    double spot;
    double strike;
    double expiry;
    double rate;
    double volatility;
    double dividend_yield = 0;
    bool is_put = false;
};

enum class VarianceReduction { plain, antithetic, control };

struct MonteCarloPrice {
    double price;
    double standard_error;
    std::optional<double> confidence_low;
    std::optional<double> confidence_high;
    bool exact;
    std::uint32_t payoffs;
    std::uint32_t independent_samples;
    std::uint32_t pilot_payoffs;
};

double black_scholes(EuropeanOption option);
double binomial(EuropeanOption option, std::uint32_t steps);
MonteCarloPrice monte_carlo(EuropeanOption option, std::uint32_t paths,
                            std::uint64_t seed, VarianceReduction mode);

}  // namespace quantforge
