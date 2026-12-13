#include "quantforge/simulation.hpp"

#include <charconv>
#include <chrono>
#include <iomanip>
#include <iostream>
#include <stdexcept>
#include <string_view>
#include <sys/resource.h>

namespace {

std::uint32_t positive(std::string_view text) {
    std::uint32_t number = 0;
    const auto parsed = std::from_chars(text.data(), text.data() + text.size(), number);
    if (parsed.ec != std::errc{} || parsed.ptr != text.data() + text.size() || number == 0) {
        throw std::invalid_argument("Expected a positive integer");
    }
    return number;
}

long peak_rss_bytes() {
    rusage usage{};
    if (getrusage(RUSAGE_SELF, &usage) != 0) {
        throw std::runtime_error("Unable to read peak RSS");
    }
#ifdef __APPLE__
    return usage.ru_maxrss;
#else
    return usage.ru_maxrss * 1024L;
#endif
}

}  // namespace

int main(int argc, char* argv[]) {
    try {
        if (argc != 6) {
            throw std::invalid_argument("Expected ASSETS PATHS STEPS WORKERS rolling|allocated");
        }
        const auto assets = positive(argv[1]);
        const std::string_view allocation = argv[5];
        if (assets > 64 || (allocation != "rolling" && allocation != "allocated")) {
            throw std::invalid_argument("Invalid asset count or allocation mode");
        }
        quantforge::SimulationInput input;
        input.paths = positive(argv[2]);
        input.steps = positive(argv[3]);
        input.seed = 42;
        input.weights.assign(assets, 1.0 / assets);
        input.annual_drift.assign(assets, 0.07);
        input.annual_covariance.assign(assets, std::vector<double>(assets, 0.01));
        for (std::size_t asset = 0; asset < assets; ++asset) {
            input.annual_covariance[asset][asset] = 0.04;
        }
        const quantforge::SimulationOptions options{
            .workers = positive(argv[4]), .reuse_buffers = allocation == "rolling"};
        const auto start = std::chrono::steady_clock::now();
        const auto result = quantforge::simulate(input, options);
        const std::chrono::duration<double> elapsed = std::chrono::steady_clock::now() - start;
        std::cout << std::setprecision(17)
            << "{\"seconds\":" << elapsed.count()
            << ",\"peak_rss_bytes\":" << peak_rss_bytes()
            << ",\"workers\":" << result.workers_used
            << ",\"rng\":\"" << quantforge::simulation_rng_version << '"'
            << ",\"mean_terminal_wealth\":" << result.mean_terminal_wealth
            << ",\"variance\":" << result.terminal_variance
            << ",\"mean_max_drawdown\":" << result.mean_max_drawdown
            << ",\"var\":" << result.historical_var
            << ",\"es\":" << result.historical_es << "}\n";
    } catch (const std::exception& error) {
        std::cerr << error.what() << '\n';
        return 1;
    }
}
