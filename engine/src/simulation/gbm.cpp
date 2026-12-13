#include "quantforge/simulation.hpp"

#include "chunks.hpp"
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

void validate_weights(const std::vector<double>& weights, std::size_t assets) {
    if (weights.size() != assets) {
        throw std::invalid_argument("Portfolio weights are not aligned");
    }
    double total = 0;
    for (double weight : weights) {
        if (!(weight >= 0 && weight <= 1)) {
            throw std::invalid_argument("Invalid portfolio weight");
        }
        total += weight;
    }
    if (std::abs(total - 1) > 1e-12) {
        throw std::invalid_argument("Simulation weights must sum to one");
    }
}

bool validate(const SimulationInput& input) {
    const auto n = input.weights.size();
    if (n == 0 || n > 64 || input.paths == 0 || input.paths > 1000000 ||
        input.steps == 0 || input.steps > 10000 ||
        input.sample_paths > std::min<std::size_t>(16, input.paths) ||
        std::uint64_t{input.paths} * input.steps * n > 2000000000ULL ||
        !std::isfinite(input.initial_wealth) || input.initial_wealth <= 0 ||
        !std::isfinite(input.periods_per_year) || input.periods_per_year <= 0 ||
        !(input.confidence > 0 && input.confidence < 1)) {
        throw std::invalid_argument("Invalid simulation dimensions or settings");
    }
    validate_weights(input.weights, n);
    if (!input.comparison_weights.empty()) {
        validate_weights(input.comparison_weights, n);
    }
    if (input.historical_returns.empty()) {
        if (input.annual_drift.size() != n || input.annual_covariance.size() != n ||
            input.bootstrap_block_length != 0 ||
            !std::all_of(input.annual_drift.begin(), input.annual_drift.end(),
                         [](double drift) { return std::isfinite(drift); })) {
            throw std::invalid_argument("Invalid GBM inputs");
        }
        return false;
    }
    if (!input.annual_drift.empty() || !input.annual_covariance.empty() ||
        input.historical_returns.size() > 100000 || input.bootstrap_block_length == 0 ||
        input.bootstrap_block_length > input.historical_returns.size()) {
        throw std::invalid_argument("Invalid historical block bootstrap inputs");
    }
    for (const auto& row : input.historical_returns) {
        if (row.size() != n || !std::all_of(row.begin(), row.end(),
                [](double value) { return std::isfinite(value) && value > -1; })) {
            throw std::invalid_argument("Invalid historical returns");
        }
    }
    return true;
}

struct Holding {
    double value;
    double log_value;
};

std::vector<Holding> holdings(double initial_wealth, const std::vector<double>& weights) {
    std::vector<Holding> result;
    result.reserve(weights.size());
    for (double weight : weights) {
        result.push_back({initial_wealth * weight,
                          weight > 0 ? std::log(initial_wealth) + std::log(weight) : 0});
    }
    return result;
}

double position_value(double weight, Holding holding, double relative, double log_relative) {
    if (weight == 0) {
        return 0;
    }
    if (std::isnormal(relative) && std::isnormal(holding.value)) {
        return holding.value * relative;
    }
    // Exponentiate the full position when its two factors cannot be represented.
    return std::exp(holding.log_value + log_relative);
}

struct Model {
    bool bootstrap;
    detail::CovarianceFactor factor;
    std::vector<double> drift;
    std::vector<std::vector<double>> historical_logs;
    double root_dt = 0;
    std::vector<Holding> holdings;
    std::vector<Holding> comparison_holdings;
};

Model prepare(const SimulationInput& input) {
    const bool bootstrap = validate(input);
    Model model{bootstrap, {{}, 0, 0}, {}, {}, 0,
                holdings(input.initial_wealth, input.weights),
                holdings(input.initial_wealth, input.comparison_weights)};
    if (bootstrap) {
        model.historical_logs = input.historical_returns;
        for (auto& row : model.historical_logs) {
            for (auto& value : row) {
                value = std::log1p(value);
            }
        }
    } else {
        model.factor = detail::factor_covariance(input.annual_covariance);
        const double dt = checked(1 / input.periods_per_year);
        model.root_dt = std::sqrt(dt);
        for (std::size_t asset = 0; asset < input.weights.size(); ++asset) {
            const auto& row = model.factor.rows[asset];
            const double variance = std::inner_product(row.begin(), row.end(), row.begin(), 0.0);
            model.drift.push_back(checked((input.annual_drift[asset] - variance / 2) * dt));
        }
    }
    return model;
}

struct Scratch {
    std::vector<double> logs;
    std::vector<double> normals;
};

void advance_gbm(const SimulationInput& input, const Model& model, Scratch& scratch,
                 std::uint32_t path, std::uint32_t step) {
    for (std::size_t i = 0; i < model.factor.rank; i += 4) {
        const auto draws = detail::normals(input.seed, path, step, static_cast<std::uint32_t>(i / 4));
        std::copy_n(draws.begin(), std::min<std::size_t>(4, model.factor.rank - i),
                    scratch.normals.begin() + i);
    }
    for (std::size_t asset = 0; asset < scratch.logs.size(); ++asset) {
        const auto& row = model.factor.rows[asset];
        const double shock = std::inner_product(row.begin(), row.end(), scratch.normals.begin(), 0.0);
        scratch.logs[asset] = checked(scratch.logs[asset] + model.drift[asset] +
                                      model.root_dt * shock);
    }
}

void summarize(SimulationResult& result, const std::vector<double>& drawdowns,
               const SimulationInput& input) {
    double mean = 0;
    double variance = 0;
    const double variance_scale =
        std::sqrt(static_cast<double>(std::max<std::size_t>(1, result.terminal_losses.size() - 1)));
    for (std::size_t i = 0; i < result.terminal_losses.size(); ++i) {
        const double terminal = result.terminal_losses[i];
        result.terminal_losses[i] = input.initial_wealth - terminal;
        const double count = static_cast<double>(i + 1);
        const double delta = terminal - mean;
        mean += delta / count;
        variance += (delta / variance_scale) * ((terminal - mean) / variance_scale);
        if (!result.comparison_losses.empty()) {
            const double comparison = result.comparison_losses[i];
            result.comparison_losses[i] = input.initial_wealth - comparison;
            const double difference = comparison - terminal;
            result.mean_terminal_difference += difference / count - result.mean_terminal_difference / count;
        }
    }
    result.mean_terminal_difference = checked(result.mean_terminal_difference);
    result.mean_terminal_wealth = checked(mean);
    result.terminal_variance = checked(variance);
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

void run_path(const SimulationInput& input, const Model& model, const SimulationOptions& options,
              std::uint32_t path, Scratch& scratch, SimulationResult& result,
              double& drawdown, const detail::StopRequested& stop) {
    std::fill(scratch.logs.begin(), scratch.logs.end(), 0);
    const bool paired = !input.comparison_weights.empty();
    double wealth = input.initial_wealth;
    double comparison = wealth;
    double peak = wealth;
    auto* sample = path < input.sample_paths ? &result.sampled_wealth[path] : nullptr;
    if (sample) {
        sample->reserve(static_cast<std::size_t>(input.steps) + 1);
        sample->push_back(wealth);
    }

    std::size_t history_row = 0;
    for (std::uint32_t step = 0; step < input.steps; ++step) {
        if (stop()) {
            return;
        }
        if (model.bootstrap) {
            if (step % input.bootstrap_block_length == 0) {
                const auto choices = static_cast<std::uint32_t>(
                    model.historical_logs.size() - input.bootstrap_block_length + 1);
                history_row = detail::block_start(input.seed, path, step, choices);
            }
            const auto& observation = model.historical_logs[history_row++];
            for (std::size_t asset = 0; asset < scratch.logs.size(); ++asset) {
                scratch.logs[asset] = checked(scratch.logs[asset] + observation[asset]);
            }
        } else if (options.reuse_buffers) {
            advance_gbm(input, model, scratch, path, step);
        } else {
            Scratch allocated{scratch.logs, std::vector<double>(model.factor.rank)};
            advance_gbm(input, model, allocated, path, step);
            scratch.logs.swap(allocated.logs);
        }

        wealth = 0;
        comparison = 0;
        for (std::size_t asset = 0; asset < scratch.logs.size(); ++asset) {
            const double weight = input.weights[asset];
            const double comparison_weight = paired ? input.comparison_weights[asset] : 0;
            if (weight > 0 || comparison_weight > 0) {
                const double relative = std::exp(scratch.logs[asset]);
                wealth += position_value(weight, model.holdings[asset], relative, scratch.logs[asset]);
                if (paired) {
                    comparison += position_value(comparison_weight, model.comparison_holdings[asset],
                                                 relative, scratch.logs[asset]);
                }
            }
        }
        wealth = checked(wealth);
        comparison = checked(comparison);
        peak = std::max(peak, wealth);
        drawdown = std::max(drawdown, 1 - wealth / peak);
        if (sample) {
            sample->push_back(wealth);
        }
    }
    result.terminal_losses[path] = wealth;
    if (paired) {
        result.comparison_losses[path] = comparison;
    }
}

}  // namespace

SimulationResult simulate(const SimulationInput& input, const SimulationOptions& options) {
    if (options.cancel && options.cancel->load(std::memory_order_relaxed)) {
        throw SimulationCancelled();
    }
    const auto model = prepare(input);
    SimulationResult result;
    result.workers_used = detail::effective_workers(input.paths, options.workers);
    result.covariance_rank = model.factor.rank;
    result.covariance_residual = model.factor.residual;
    result.terminal_losses.resize(input.paths);
    result.sampled_wealth.resize(input.sample_paths);
    if (!input.comparison_weights.empty()) {
        result.comparison_losses.resize(input.paths);
    }
    std::vector<double> drawdowns(input.paths);
    std::vector<Scratch> scratch(result.workers_used, {
        std::vector<double>(input.weights.size()), std::vector<double>(model.factor.rank)});
    detail::run_chunks(input.paths, result.workers_used, options.cancel,
        [&](auto worker, auto begin, auto end, const auto& stop) {
            for (auto path = begin; path < end && !stop(); ++path) {
                run_path(input, model, options, path, scratch[worker], result, drawdowns[path], stop);
            }
        });
    summarize(result, drawdowns, input);
    if (options.cancel && options.cancel->load(std::memory_order_relaxed)) {
        throw SimulationCancelled();
    }
    return result;
}

}  // namespace quantforge
