#include "quantforge/simulation.hpp"
#include "philox.hpp"

#include <array>
#include <cmath>
#include <stdexcept>

using namespace quantforge;

void require_test(bool passed, const char* message) {
    if (!passed) {
        throw std::runtime_error(message);
    }
}

int main() {
    require_test(detail::philox({}, {}) == std::array<std::uint32_t, 4>{
        0x6627e8d5, 0xe169c58d, 0xbc57ac4c, 0x9b00dbd8}, "Philox known answer");
    SimulationInput input;
    input.annual_drift = {0.1};
    input.annual_covariance = {{0}};
    input.weights = {1};
    input.steps = 2;
    input.periods_per_year = 2;
    input.paths = 16;
    input.sample_paths = 1;
    auto result = simulate(input);
    require_test(result.covariance_rank == 0, "Zero covariance rank");
    require_test(std::abs(result.mean_terminal_wealth - std::exp(0.1)) < 1e-14, "Zero-vol wealth");
    require_test(result.sampled_wealth[0].size() == 3, "Sample includes starting wealth");

    input.annual_drift = {750};
    input.initial_wealth = 1e-300;
    input.steps = 1;
    input.periods_per_year = 1;
    result = simulate(input);
    const double large_relative = std::exp(750 + std::log(input.initial_wealth));
    require_test(std::abs(result.mean_terminal_wealth / large_relative - 1) < 1e-13,
                 "Representable wealth with overflowing price relative");

    input.annual_drift = {-750};
    input.initial_wealth = 1e300;
    result = simulate(input);
    const double small_relative = std::exp(-750 + std::log(input.initial_wealth));
    require_test(std::abs(result.mean_terminal_wealth / small_relative - 1) < 1e-13,
                 "Representable wealth with underflowing price relative");

    input.annual_drift = {0.1};
    input.initial_wealth = 1;
    input.annual_covariance = {{0.04}};
    input.steps = 1;
    input.periods_per_year = 1;
    input.paths = 100000;
    result = simulate(input);
    const double variance = std::exp(0.2) * std::expm1(0.04);
    require_test(std::abs(result.mean_terminal_wealth - std::exp(0.1)) < 0.004, "GBM mean");
    require_test(std::abs(result.terminal_variance - variance) < 0.002, "GBM variance");

    input.annual_drift = {0.1, 0.1};
    input.annual_covariance = {{0.04, 0.04}, {0.04, 0.04}};
    input.weights = {0.5, 0.5};
    input.paths = 50;
    require_test(simulate(input).covariance_rank == 1, "Rank-one PSD");
    input.annual_covariance[0][1] = input.annual_covariance[1][0] = 0.08;
    try {
        simulate(input);
    } catch (const std::invalid_argument&) {
        return 0;
    }
    throw std::runtime_error("Accepted indefinite covariance");
}
