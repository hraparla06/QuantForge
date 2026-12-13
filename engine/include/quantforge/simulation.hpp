#pragma once

#include <atomic>
#include <cstddef>
#include <cstdint>
#include <stdexcept>
#include <string_view>
#include <vector>

namespace quantforge {

inline constexpr std::string_view simulation_rng_version = "philox4x32-10-box-muller-v1";

struct SimulationInput {
    std::vector<double> annual_drift;
    std::vector<std::vector<double>> annual_covariance;
    std::vector<double> weights;
    std::vector<double> comparison_weights;
    std::vector<std::vector<double>> historical_returns;
    std::size_t bootstrap_block_length = 0;
    double initial_wealth = 1;
    double periods_per_year = 252;
    double confidence = 0.95;
    std::uint64_t seed = 0;
    std::uint32_t paths = 10000;
    std::uint32_t steps = 30;
    std::size_t sample_paths = 0;
};

struct SimulationOptions {
    std::uint32_t workers = 1;
    const std::atomic<bool>* cancel = nullptr;
    bool reuse_buffers = true;
};

class SimulationCancelled : public std::runtime_error {
public:
    SimulationCancelled() : std::runtime_error("Simulation cancelled") {}
};

struct SimulationResult {
    std::vector<double> terminal_losses;
    std::vector<std::vector<double>> sampled_wealth;
    std::vector<double> comparison_losses;
    double mean_terminal_difference = 0;
    std::uint32_t workers_used = 1;
    double mean_terminal_wealth = 0;
    double terminal_variance = 0;
    double mean_max_drawdown = 0;
    double historical_var = 0;
    double historical_es = 0;
    std::size_t covariance_rank = 0;
    double covariance_residual = 0;
};

SimulationResult simulate(const SimulationInput& input, const SimulationOptions& options = {});

}  // namespace quantforge
