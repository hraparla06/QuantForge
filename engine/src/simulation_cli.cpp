#include "simulation_cli.hpp"

#include "quantforge/simulation.hpp"
#include <simdjson.h>

#include <charconv>
#include <filesystem>
#include <iomanip>
#include <iostream>
#include <limits>
#include <locale>
#include <stdexcept>
#include <unistd.h>
#ifdef __linux__
#include <sys/resource.h>
#endif

namespace {

using simdjson::dom::element;

std::vector<double> numbers(element array) {
    std::vector<double> result;
    for (auto value : array.get_array().value()) {
        result.push_back(value.get_double().value());
    }
    return result;
}

quantforge::SimulationInput read_request(const char* path) {
    if (!std::filesystem::is_regular_file(path) ||
        std::filesystem::file_size(path) > 64 * 1024) {
        throw std::invalid_argument("Simulation input must be a bounded regular file");
    }
    simdjson::dom::parser parser;
    const auto request = parser.load(path).get_object().value();
    if (request["schema_version"].get_int64().value() != 1) {
        throw std::invalid_argument("Unsupported simulation schema");
    }
    quantforge::SimulationInput input;
    input.annual_drift = numbers(request["annual_drift"].value());
    input.weights = numbers(request["weights"].value());
    for (auto row : request["annual_covariance"].get_array().value()) {
        input.annual_covariance.push_back(numbers(row));
    }
    const auto paths = request["paths"].get_uint64().value();
    const auto steps = request["steps"].get_uint64().value();
    if (input.weights.size() > 32 || paths > 100000 || steps > 252 ||
        paths * steps * input.weights.size() * input.weights.size() > 500000000) {
        throw std::invalid_argument("Simulation exceeds the runtime budget");
    }
    input.paths = static_cast<std::uint32_t>(paths);
    input.steps = static_cast<std::uint32_t>(steps);
    input.seed = request["seed"].get_uint64().value();
    return input;
}

}  // namespace

int run_simulation_cli(int argc, char* argv[]) {
    alarm(45);
    try {
        if (argc != 4) {
            throw std::invalid_argument("Expected simulate INPUT THREADS");
        }
        std::uint32_t threads = 0;
        const std::string_view argument = argv[3];
        const auto parsed = std::from_chars(argument.data(), argument.data() + argument.size(), threads);
        if (parsed.ec != std::errc{} || parsed.ptr != argument.data() + argument.size() ||
            threads == 0 || threads > 4) {
            throw std::invalid_argument("Expected one to four native threads");
        }
#ifdef __linux__
        constexpr rlim_t budget = 512 * 1024 * 1024;
        const rlimit limits{budget, budget};
        if (setrlimit(RLIMIT_AS, &limits) != 0) {
            throw std::runtime_error("Could not set native memory budget");
        }
#endif
        const auto input = read_request(argv[2]);
        const auto result = quantforge::simulate(input, {.workers = threads});
        std::cout.imbue(std::locale::classic());
        std::cout << std::setprecision(std::numeric_limits<double>::max_digits10)
            << "{\"schema_version\":1,\"model_version\":\"gbm-v1\",\"rng_version\":\""
            << quantforge::simulation_rng_version << '"'
            << ",\"mean_terminal_wealth\":" << result.mean_terminal_wealth
            << ",\"terminal_variance\":" << result.terminal_variance
            << ",\"mean_max_drawdown\":" << result.mean_max_drawdown
            << ",\"var\":" << result.historical_var
            << ",\"es\":" << result.historical_es
            << ",\"covariance_rank\":" << result.covariance_rank
            << ",\"covariance_residual\":" << result.covariance_residual << "}\n";
        return 0;
    } catch (const std::invalid_argument& error) {
        std::cerr << error.what() << '\n';
        return 2;
    } catch (const simdjson::simdjson_error& error) {
        std::cerr << error.what() << '\n';
        return 2;
    } catch (const std::overflow_error& error) {
        std::cerr << error.what() << '\n';
        return 2;
    } catch (const std::exception& error) {
        std::cerr << error.what() << '\n';
        return 1;
    }
}
