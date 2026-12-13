#pragma once

#include <cstddef>
#include <cstdint>
#include <vector>

namespace quantforge {

struct SimulationInput {
    std::vector<double> annual_drift;
    std::vector<std::vector<double>> annual_covariance;
    std::vector<double> weights;
    double initial_wealth = 1;
    double periods_per_year = 252;
    double confidence = 0.95;
    std::uint64_t seed = 0;
    std::uint32_t paths = 10000;
    std::uint32_t steps = 30;
    std::size_t sample_paths = 0;
};

struct SimulationResult {
    std::vector<double> terminal_losses;
    std::vector<std::vector<double>> sampled_wealth;
    double mean_terminal_wealth = 0;
    double terminal_variance = 0;
    double mean_max_drawdown = 0;
    double historical_var = 0;
    double historical_es = 0;
    std::size_t covariance_rank = 0;
    double covariance_residual = 0;
};

SimulationResult simulate(const SimulationInput& input);

}  // namespace quantforge
