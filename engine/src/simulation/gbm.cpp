#include "quantforge/simulation.hpp"

#include "covariance.hpp"
#include "philox.hpp"

#include <algorithm>
#include <cmath>
#include <numeric>
#include <stdexcept>

namespace quantforge {
namespace {

double checked(double value) {
    if (!std::isfinite(value)) {
        throw std::overflow_error("Simulation produced a nonfinite value");
    }
    return value;
}

void validate(const SimulationInput& input) {
    const auto n = input.weights.size();
    if (n == 0 || n > 64 || input.annual_drift.size() != n ||
        input.annual_covariance.size() != n || input.paths == 0 ||
        input.paths > 1000000 || input.steps == 0 || input.steps > 10000 ||
        input.sample_paths > std::min<std::size_t>(16, input.paths) ||
        std::uint64_t{input.paths} * input.steps * n > 2000000000ULL ||
        !std::isfinite(input.initial_wealth) || input.initial_wealth <= 0 ||
        !std::isfinite(input.periods_per_year) || input.periods_per_year <= 0 ||
        !(input.confidence > 0 && input.confidence < 1)) {
        throw std::invalid_argument("Invalid simulation dimensions or settings");
    }
    double total = 0;
    for (std::size_t asset = 0; asset < n; ++asset) {
        const double weight = input.weights[asset];
        if (!(weight >= 0 && weight <= 1) || !std::isfinite(input.annual_drift[asset])) {
            throw std::invalid_argument("Invalid portfolio weight or GBM drift");
        }
        total += weight;
    }
    if (std::abs(total - 1) > 1e-12) {
        throw std::invalid_argument("Simulation weights must sum to one");
    }
}

void summarize(SimulationResult& result, const std::vector<double>& drawdowns,
               const SimulationInput& input) {
    double mean = 0;
    double squares = 0;
    for (std::size_t i = 0; i < result.terminal_losses.size(); ++i) {
        const double terminal = result.terminal_losses[i];
        result.terminal_losses[i] = input.initial_wealth - terminal;
        const double delta = terminal - mean;
        mean += delta / static_cast<double>(i + 1);
        squares += delta * (terminal - mean);
    }
    result.mean_terminal_wealth = checked(mean);
    result.terminal_variance = result.terminal_losses.size() > 1
        ? checked(squares / static_cast<double>(result.terminal_losses.size() - 1)) : 0;
    result.mean_max_drawdown = std::accumulate(drawdowns.begin(), drawdowns.end(), 0.0) /
        static_cast<double>(drawdowns.size());
    auto sorted = result.terminal_losses;
    std::sort(sorted.begin(), sorted.end());
    const double count = static_cast<double>(sorted.size());
    const auto rank = static_cast<std::size_t>(std::max(1.0, std::ceil(input.confidence * count)));
    result.historical_var = sorted[rank - 1];
    const double tail = (1 - input.confidence) * count;
    const auto whole = static_cast<std::size_t>(tail);
    double es = 0;
    for (std::size_t i = 0; i < whole; ++i) {
        es += sorted[sorted.size() - 1 - i] / tail;
    }
    if (whole < sorted.size()) {
        es += sorted[sorted.size() - 1 - whole] * ((tail - whole) / tail);
    }
    result.historical_es = checked(es);
}

}  // namespace

SimulationResult simulate(const SimulationInput& input) {
    validate(input);
    const auto factor = detail::factor_covariance(input.annual_covariance);
    const double dt = 1 / input.periods_per_year;
    const double root_dt = std::sqrt(dt);
    const auto assets = input.weights.size();
    std::vector<double> drift(assets);
    for (std::size_t asset = 0; asset < assets; ++asset) {
        double variance = 0;
        for (double loading : factor.rows[asset]) {
            variance += loading * loading;
        }
        drift[asset] = checked((input.annual_drift[asset] - variance / 2) * dt);
    }

    SimulationResult result;
    result.covariance_rank = factor.rank;
    result.covariance_residual = factor.residual;
    result.terminal_losses.resize(input.paths);
    result.sampled_wealth.resize(input.sample_paths);
    std::vector<double> drawdowns(input.paths);
    std::vector<double> logs(assets);
    std::vector<double> normals(factor.rank);
    for (std::uint32_t path = 0; path < input.paths; ++path) {
        std::fill(logs.begin(), logs.end(), 0);
        double wealth = input.initial_wealth;
        double peak = wealth;
        if (path < input.sample_paths) {
            result.sampled_wealth[path].reserve(static_cast<std::size_t>(input.steps) + 1);
            result.sampled_wealth[path].push_back(wealth);
        }
        for (std::uint32_t step = 0; step < input.steps; ++step) {
            for (std::size_t i = 0; i < factor.rank; i += 4) {
                const auto draws = detail::normals(input.seed, path, step,
                                                   static_cast<std::uint32_t>(i / 4));
                std::copy_n(draws.begin(), std::min<std::size_t>(4, factor.rank - i),
                            normals.begin() + i);
            }
            wealth = 0;
            for (std::size_t asset = 0; asset < assets; ++asset) {
                const double shock = std::inner_product(factor.rows[asset].begin(),
                    factor.rows[asset].end(), normals.begin(), 0.0);
                logs[asset] = checked(logs[asset] + drift[asset] + root_dt * shock);
                if (input.weights[asset] > 0) {
                    wealth += input.weights[asset] * std::exp(logs[asset]);
                }
            }
            wealth = checked(input.initial_wealth * wealth);
            peak = std::max(peak, wealth);
            drawdowns[path] = std::max(drawdowns[path], 1 - wealth / peak);
            if (path < input.sample_paths) {
                result.sampled_wealth[path].push_back(wealth);
            }
        }
        result.terminal_losses[path] = wealth;
    }
    summarize(result, drawdowns, input);
    return result;
}

}  // namespace quantforge
