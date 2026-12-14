#include "options_cli.hpp"

#include "quantforge/options.hpp"
#include <simdjson.h>

#include <filesystem>
#include <iomanip>
#include <iostream>
#include <limits>
#include <locale>
#include <stdexcept>

namespace {

void estimate(std::ostream& out, quantforge::MonteCarloPrice result) {
    out << "{\"price\":" << result.price
        << ",\"standard_error\":" << result.standard_error
        << ",\"confidence_low\":";
    if (result.confidence_low) out << *result.confidence_low;
    else out << "null";
    out << ",\"confidence_high\":";
    if (result.confidence_high) out << *result.confidence_high;
    else out << "null";
    out << ",\"exact\":" << (result.exact ? "true" : "false")
        << ",\"payoffs\":" << result.payoffs
        << ",\"independent_samples\":" << result.independent_samples
        << ",\"pilot_payoffs\":" << result.pilot_payoffs << '}';

}

}  // namespace

int run_options_cli(int argc, char* argv[]) {
    try {
        if (argc != 3 || !std::filesystem::is_regular_file(argv[2]) ||
            std::filesystem::file_size(argv[2]) > 16 * 1024) {
            throw std::invalid_argument("expected option with a bounded JSON request");
        }
        simdjson::dom::parser parser;
        const auto doc = parser.load(argv[2]).get_object().value();
        if (doc.size() != 11 || doc["version"].get_int64().value() != 1) {
            throw std::invalid_argument("invalid option request version or fields");
        }
        const auto kind = doc["kind"].get_string().value();
        if (kind != "call" && kind != "put") {
            throw std::invalid_argument("kind must be call or put");
        }
        const quantforge::EuropeanOption option{
            .spot = doc["spot"].get_double().value(),
            .strike = doc["strike"].get_double().value(),
            .expiry = doc["expiry_years"].get_double().value(),
            .rate = doc["rate"].get_double().value(),
            .volatility = doc["volatility"].get_double().value(),
            .dividend_yield = doc["dividend_yield"].get_double().value(),
            .is_put = kind == "put",
        };
        const auto paths = doc["paths"].get_uint64().value();
        const auto steps = doc["tree_steps"].get_uint64().value();
        const auto seed = doc["seed"].get_uint64().value();
        if (paths > 1000000 || steps > 1024) {
            throw std::invalid_argument("option pricing workload exceeds configured bounds");
        }
        const auto closed = quantforge::black_scholes(option);
        const auto tree = quantforge::binomial(option, static_cast<std::uint32_t>(steps));
        const auto plain = quantforge::monte_carlo(option, static_cast<std::uint32_t>(paths),
            seed, quantforge::VarianceReduction::plain);
        const auto paired = quantforge::monte_carlo(option, static_cast<std::uint32_t>(paths),
            seed, quantforge::VarianceReduction::antithetic);
        const auto control = quantforge::monte_carlo(option, static_cast<std::uint32_t>(paths),
            seed, quantforge::VarianceReduction::control);
        std::cout.imbue(std::locale::classic());
        std::cout << std::setprecision(std::numeric_limits<double>::max_digits10)
                  << "{\"version\":1,\"model\":\"european-gbm-v1\",\"rng\":\"philox4x32-10-box-muller-v1\""
                  << ",\"black_scholes\":" << closed << ",\"crr\":" << tree << ",\"plain\":";
        estimate(std::cout, plain);
        std::cout << ",\"antithetic\":";
        estimate(std::cout, paired);
        std::cout << ",\"control\":";
        estimate(std::cout, control);
        std::cout << "}\n";
        return 0;
    } catch (const std::exception& error) {
        std::cerr << error.what() << '\n';
        return 2;
    }
}
