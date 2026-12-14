#include "quantforge/options.hpp"

#include "philox.hpp"

#include <algorithm>
#include <cmath>
#include <stdexcept>
#include <vector>

namespace quantforge {
namespace {

void validate(EuropeanOption x) {
    if (!(x.spot >= 1e-8 && x.spot <= 1e12 &&
          x.strike >= 1e-8 && x.strike <= 1e12 &&
          x.expiry >= 0 && x.expiry <= 10 &&
          x.volatility >= 0 && x.volatility <= 5 &&
          x.rate >= -1 && x.rate <= 1 &&
          x.dividend_yield >= -1 && x.dividend_yield <= 1)) {
        throw std::invalid_argument("option input outside supported domain");
    }
}

double payoff(EuropeanOption x, double underlying) {
    return std::max(0.0, x.is_put ? x.strike - underlying : underlying - x.strike);
}

double deterministic(EuropeanOption x) {
    const double spot_pv = x.spot * std::exp(-x.dividend_yield * x.expiry);
    const double strike_pv = x.strike * std::exp(-x.rate * x.expiry);
    return std::max(0.0, x.is_put ? strike_pv - spot_pv : spot_pv - strike_pv);
}

double normal_cdf(double value) {
    return 0.5 * std::erfc(-value / std::sqrt(2.0));
}

struct Samples {
    std::uint32_t count = 0;
    double mean = 0;
    double squares = 0;

    void add(double value) {
        ++count;
        const double delta = value - mean;
        mean += delta / count;
        squares += delta * (value - mean);
    }
};

}  // namespace

double black_scholes(EuropeanOption x) {
    validate(x);
    const double sigma_t = x.volatility * std::sqrt(x.expiry);
    if (sigma_t == 0) {
        return deterministic(x);
    }
    const double d1 = (std::log(x.spot / x.strike) +
        (x.rate - x.dividend_yield) * x.expiry) / sigma_t + sigma_t / 2;
    const double d2 = d1 - sigma_t;
    const double underlying = x.spot * std::exp(-x.dividend_yield * x.expiry);
    const double strike = x.strike * std::exp(-x.rate * x.expiry);
    if (x.is_put) {
        return std::max(0.0, strike * normal_cdf(-d2) - underlying * normal_cdf(-d1));
    }
    return std::max(0.0, underlying * normal_cdf(d1) - strike * normal_cdf(d2));
}

double binomial(EuropeanOption x, std::uint32_t steps) {
    validate(x);
    if (steps == 0 || steps > 1024) {
        throw std::invalid_argument("tree requires 1–1024 steps");
    }
    const double dt = x.expiry / steps;
    const double up = x.volatility * std::sqrt(dt);
    if (up == 0) {
        return deterministic(x);
    }
    const double growth = (x.rate - x.dividend_yield) * dt;
    if (growth < -up || growth > up) {
        throw std::invalid_argument("tree probability outside [0,1]; increase steps or use Black-Scholes");
    }
    const double p = std::expm1(growth + up) / std::expm1(2 * up);
    const double discount = std::exp(-x.rate * dt);
    std::vector<double> nodes(steps + 1);
    for (std::uint32_t i = 0; i <= steps; ++i) {
        nodes[i] = payoff(x, x.spot * std::exp((2.0 * i - steps) * up));
    }
    for (std::uint32_t layer = steps; layer > 0; --layer) {
        for (std::uint32_t i = 0; i < layer; ++i) {
            nodes[i] = discount * ((1 - p) * nodes[i] + p * nodes[i + 1]);
        }
    }
    return nodes.front();
}

MonteCarloPrice monte_carlo(EuropeanOption x, std::uint32_t paths,
                            std::uint64_t seed, VarianceReduction mode) {
    validate(x);
    if (paths < 128 || paths > 1000000 || paths % 2 != 0) {
        throw std::invalid_argument("Monte Carlo requires an even payoff budget of 128–1000000");
    }
    const bool paired = mode == VarianceReduction::antithetic;
    const bool control = mode == VarianceReduction::control;
    const std::uint32_t pilot = control ? paths / 8 : 0;
    const std::uint32_t count = paired ? paths / 2 : paths - pilot;
    const double sigma_t = x.volatility * std::sqrt(x.expiry);
    if (sigma_t == 0) {
        const double value = deterministic(x);
        return {value, 0, value, value, true, 0, 0, 0};
    }

    const double discount = std::exp(-x.rate * x.expiry);
    const double carry = (x.rate - x.dividend_yield) * x.expiry - sigma_t * sigma_t / 2;
    const double expected_underlying = x.spot * std::exp(-x.dividend_yield * x.expiry);
    const auto underlying = [&](double normal) {
        return x.spot * std::exp(carry + sigma_t * normal);
    };
    const auto normal = [seed](std::uint32_t path) {
        return detail::normals(seed, path, 0, 0)[0];
    };

    Samples control_samples, pilot_samples;
    double covariance = 0;
    for (std::uint32_t i = 0; i < pilot; ++i) {
        const double terminal = underlying(normal(i));
        const double predicted = discount * terminal;
        const double observed = discount * payoff(x, terminal);
        const double old_control_mean = control_samples.mean;
        control_samples.add(predicted);
        pilot_samples.add(observed);
        covariance += (predicted - old_control_mean) * (observed - pilot_samples.mean);
    }
    const double coefficient = control_samples.squares > 0 ?
        covariance / control_samples.squares : 0;

    Samples estimates;
    for (std::uint32_t i = 0; i < count; ++i) {
        const double draw = normal(i + pilot);
        const double terminal = underlying(draw);
        double value = discount * payoff(x, terminal);
        if (paired) {
            value = (value + discount * payoff(x, underlying(-draw))) / 2;
        } else if (control) {
            value -= coefficient * (discount * terminal - expected_underlying);
        }
        estimates.add(value);
    }
    const double standard_error =
        std::sqrt(std::max(0.0, estimates.squares / (count - 1) / count));
    if (standard_error == 0) {
        return {estimates.mean, 0, std::nullopt, std::nullopt, false, paths, count, pilot};
    }
    constexpr double normal_95 = 1.959963984540054;
    return {estimates.mean, standard_error, estimates.mean - normal_95 * standard_error,
            estimates.mean + normal_95 * standard_error, false, paths, count, pilot};
}

}  // namespace quantforge
