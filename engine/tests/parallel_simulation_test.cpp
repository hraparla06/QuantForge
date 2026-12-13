#include "quantforge/simulation.hpp"

#include "chunks.hpp"

#include <atomic>
#include <cmath>
#include <stdexcept>

using namespace quantforge;

void expect(bool condition, const char* message) {
    if (!condition) {
        throw std::runtime_error(message);
    }
}

int main() {
    SimulationInput input;
    input.annual_drift = {0.08, 0.02};
    input.annual_covariance = {{0.04, 0.01}, {0.01, 0.09}};
    input.weights = {0.7, 0.3};
    input.comparison_weights = input.weights;
    input.paths = 513;
    input.steps = 5;
    input.sample_paths = 3;
    input.seed = 123;

    const auto serial = simulate(input);
    expect(serial.sampled_wealth.size() == input.sample_paths, "Unexpected retained paths");
    expect(serial.sampled_wealth.front().size() == input.steps + 1, "Unexpected sample length");
    for (std::uint32_t workers : {2, 4}) {
        const auto parallel = simulate(input, {.workers = workers});
        expect(parallel.terminal_losses == serial.terminal_losses, "Thread-dependent terminal losses");
        expect(parallel.sampled_wealth == serial.sampled_wealth, "Thread-dependent path samples");
        expect(parallel.comparison_losses == parallel.terminal_losses, "Shared prices must yield identical portfolios");
        expect(parallel.mean_terminal_difference == 0, "Identical comparison delta");
        expect(parallel.historical_es == serial.historical_es, "Thread-dependent ES");
        expect(parallel.terminal_variance == serial.terminal_variance, "Thread-dependent variance");
        expect(parallel.mean_max_drawdown == serial.mean_max_drawdown, "Thread-dependent drawdown");
    }
    const auto allocated = simulate(input, {.workers = 2, .reuse_buffers = false});
    expect(allocated.terminal_losses == serial.terminal_losses, "Allocation strategy changed results");

    auto moment_input = input;
    moment_input.paths = 100000;
    moment_input.steps = 1;
    moment_input.periods_per_year = 1;
    moment_input.sample_paths = 0;
    const auto moment = simulate(moment_input, {.workers = 4});
    double expected_variance = 0;
    for (std::size_t i = 0; i < 2; ++i) {
        for (std::size_t j = 0; j < 2; ++j) {
            expected_variance += input.weights[i] * input.weights[j] *
                std::exp(input.annual_drift[i] + input.annual_drift[j]) *
                std::expm1(input.annual_covariance[i][j]);
        }
    }
    expect(std::abs(moment.terminal_variance - expected_variance) < 0.001,
           "Correlated GBM variance differs from the analytical moment");

    input.annual_drift.clear();
    input.annual_covariance.clear();
    input.historical_returns = {{0.1, 0}, {0, 0.2}};
    input.bootstrap_block_length = 2;
    input.steps = 4;
    input.weights = {1, 0};
    input.comparison_weights = {0, 1};
    const auto bootstrap = simulate(input, {.workers = 4});
    for (std::size_t path = 0; path < input.paths; ++path) {
        expect(std::abs(bootstrap.terminal_losses[path] - (1 - 1.21)) < 1e-14, "Incorrect consecutive blocks");
        expect(std::abs(bootstrap.comparison_losses[path] - (1 - 1.44)) < 1e-14, "Incorrect paired bootstrap");
    }
    expect(std::abs(bootstrap.mean_terminal_difference - 0.23) < 1e-14, "Incorrect paired delta");
    auto varied = input;
    varied.historical_returns.push_back({0.3, 0.4});
    varied.steps = 2;
    const auto varied_result = simulate(varied, {.workers = 4});
    bool saw_first = false;
    bool saw_second = false;
    for (double loss : varied_result.terminal_losses) {
        const bool first = std::abs(loss - (1 - 1.1)) < 1e-14;
        const bool second = std::abs(loss - (1 - 1.3)) < 1e-14;
        expect(first || second, "Bootstrap block wrapped or crossed a boundary");
        saw_first |= first;
        saw_second |= second;
    }
    expect(saw_first && saw_second, "Expected both valid block starts");

    input.bootstrap_block_length = 3;
    bool invalid_block = false;
    try {
        simulate(input);
    } catch (const std::invalid_argument&) {
        invalid_block = true;
    }
    expect(invalid_block, "Invalid historical block length was accepted");
    input.bootstrap_block_length = 2;

    std::atomic<bool> cancel{true};
    bool cancelled = false;
    try {
        simulate(input, {.workers = 2, .cancel = &cancel});
    } catch (const SimulationCancelled&) {
        cancelled = true;
    }
    expect(cancelled, "Pre-cancellation returned results");

    cancel = false;
    cancelled = false;
    try {
        detail::run_chunks(513, 4, &cancel, [&](auto, auto, auto, const auto& stop) {
            cancel = true;
            expect(stop(), "Workers did not observe in-flight cancellation");
            cancel = false;
        });
    } catch (const SimulationCancelled&) {
        cancelled = true;
    }
    expect(cancelled, "In-flight cancellation returned results");

    bool failed = false;
    try {
        detail::run_chunks(513, 4, nullptr, [](auto, auto, auto, const auto&) {
            throw std::logic_error("worker failure");
        });
    } catch (const std::logic_error&) {
        failed = true;
    }
    expect(failed, "Worker exception was discarded");
}
