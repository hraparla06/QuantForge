#include "risk_cli.hpp"

#include "quantforge/risk.hpp"
#include <simdjson.h>

#include <cstdio>
#include <cstdlib>
#include <filesystem>
#include <fstream>
#include <iomanip>
#include <iostream>
#include <limits>
#include <locale>
#include <sstream>
#include <string_view>
#include <unordered_set>
#include <unistd.h>

namespace {

namespace fs = std::filesystem;
using simdjson::ondemand::value;

template <typename Value, typename Read>
std::vector<Value> read_array(value input, Read read) {
    std::vector<Value> result;
    auto array = input.get_array().value();
    for (auto item : array) {
        result.push_back(read(item.value()));
    }
    return result;
}

quantforge::RiskInput read_input(const fs::path& path) {
    constexpr std::uintmax_t max_input = 8 * 1024 * 1024;
    std::error_code error;
    if (!fs::is_regular_file(path, error)) {
        throw std::invalid_argument("Input must be a readable regular file");
    }
    const auto size = fs::file_size(path, error);
    if (error || size > max_input) {
        throw std::invalid_argument("Input is unreadable or exceeds 8 MiB");
    }
    std::string bytes(static_cast<std::size_t>(size), '\0');
    std::ifstream file(path, std::ios::binary);
    if (!file.read(bytes.data(), static_cast<std::streamsize>(bytes.size())) ||
        file.peek() != std::char_traits<char>::eof() || file.bad()) {
        throw std::invalid_argument("Failed to read stable input file");
    }

    const simdjson::padded_string json(bytes);
    simdjson::ondemand::parser parser;
    auto document = parser.iterate(json).value();
    std::unordered_set<std::string_view> fields;
    auto read_string = [](value item) { return std::string(item.get_string().value()); };
    auto read_number = [](value item) { return item.get_double().value(); };
    quantforge::RiskInput input;
    for (auto field : document.get_object()) {
        const auto key = field.unescaped_key().value();
        if (!fields.insert(key).second) {
            throw std::invalid_argument("Duplicate input field");
        }
        auto item = field.value().value();
        if (key == "instrument_ids") {
            input.instrument_ids = read_array<std::string>(item, read_string);
        } else if (key == "dates") {
            input.dates = read_array<std::string>(item, read_string);
        } else if (key == "prices") {
            input.prices = read_array<std::vector<double>>(item, [&](value row) {
                return read_array<double>(row, read_number);
            });
        } else if (key == "weights") {
            input.weights = read_array<double>(item, read_number);
        } else if (key == "confidence") {
            input.confidence = read_number(item);
        } else if (key == "annual_risk_free_rate") {
            input.annual_risk_free_rate = read_number(item);
        } else if (key == "schema_version" || key == "horizon_periods") {
            if (item.get_int64().value() != 1) {
                throw std::invalid_argument("Unsupported version or horizon");
            }
        } else if (key == "currency" || key == "frequency" || key == "missing_data_policy") {
            const std::string_view expected = key == "currency" ? "USD" :
                key == "frequency" ? "daily" : "reject";
            if (item.get_string().value() != expected) {
                throw std::invalid_argument("Unsupported currency, frequency or missing-data policy");
            }
        } else {
            throw std::invalid_argument("Unknown input field");
        }
    }
    if (fields.size() != (fields.contains("annual_risk_free_rate") ? 11 : 10)) {
        throw std::invalid_argument("Missing required input field");
    }
    if (document.current_location().error() != simdjson::OUT_OF_BOUNDS) {
        throw std::invalid_argument("Unexpected data after the risk request");
    }
    return input;
}

void write_json(std::ostream& out, std::string_view value) {
    constexpr std::string_view hex = "0123456789abcdef";
    out << '"';
    for (unsigned char byte : value) {
        if (byte < 32) {
            out << "\\u00" << hex[byte >> 4] << hex[byte & 15];
        } else {
            if (byte == '"' || byte == '\\') {
                out << '\\';
            }
            out << static_cast<char>(byte);
        }
    }
    out << '"';
}

void write_json(std::ostream& out, double value) {
    out << value;
}

void write_json(std::ostream& out, std::optional<double> value) {
    if (value) {
        write_json(out, *value);
    } else {
        out << "null";
    }
}

template <typename Value>
void write_json(std::ostream& out, const std::vector<Value>& values) {
    out << '[';
    bool first = true;
    for (const auto& value : values) {
        if (!first) {
            out << ',';
        }
        first = false;
        write_json(out, value);
    }
    out << ']';
}

std::string report_json(const quantforge::RiskInput& input, const quantforge::RiskResult& risk) {
    std::ostringstream out;
    out.imbue(std::locale::classic());
    out << std::setprecision(std::numeric_limits<double>::max_digits10);
    out << "{\"schema_version\":1,\"horizon_periods\":1";
    auto field = [&](std::string_view key, const auto& value) {
        out << ",\n";
        write_json(out, key);
        out << ':';
        write_json(out, value);
    };
    field("instrument_ids", input.instrument_ids);
    field("dates", std::vector<std::string>(input.dates.begin() + 1, input.dates.end()));
    field("confidence", input.confidence);
    field("asset_simple_returns", risk.asset_simple_returns);
    field("asset_log_returns", risk.asset_log_returns);
    field("portfolio_simple_returns", risk.portfolio_simple_returns);
    field("portfolio_log_returns", risk.portfolio_log_returns);
    field("covariance", risk.covariance);
    field("correlation", risk.correlation);
    field("annualized_volatility", risk.annualized_volatility);
    field("max_drawdown", risk.max_drawdown);
    field("historical_var", risk.historical_var);
    field("historical_es", risk.historical_es);
    field("annualized_sharpe", risk.annualized_sharpe);
    field("annualized_risk_contributions", risk.annualized_risk_contributions);
    out << "}\n";
    return std::move(out).str();
}

void publish(const fs::path& input, const fs::path& output, const std::string& report) {
    if (fs::exists(output) && fs::equivalent(input, output)) {
        throw std::runtime_error("Output and input refer to the same file");
    }
    std::string staging = (output.parent_path() / ".quantforge-report-XXXXXX").string();
    const int descriptor = mkstemp(staging.data());
    if (descriptor < 0) {
        throw std::runtime_error("Cannot create a temporary output file");
    }
    // mkstemp creates a private file in the destination directory.
    std::FILE* file = fdopen(descriptor, "wb");
    if (!file) {
        close(descriptor);
        std::remove(staging.c_str());
        throw std::runtime_error("Cannot open the temporary output file");
    }
    const bool wrote = std::fwrite(report.data(), 1, report.size(), file) == report.size();
    const bool closed = std::fclose(file) == 0;
    if (!(wrote && closed && std::rename(staging.c_str(), output.c_str()) == 0)) {
        std::remove(staging.c_str());
        throw std::runtime_error("Cannot publish the risk report");
    }
}

int fail(int status, std::string_view code, std::string_view message) {
    std::cerr << "{\"code\":";
    write_json(std::cerr, code);
    std::cerr << ",\"message\":";
    write_json(std::cerr, message);
    std::cerr << "}\n";
    return status;
}

}  // namespace

int run_risk_cli(int argc, char* argv[]) {
    if (argc != 6 || std::string_view(argv[2]) != "--input" ||
        std::string_view(argv[4]) != "--output") {
        return fail(2, "usage", "Expected risk --input PATH --output PATH");
    }
    try {
        const auto input = read_input(argv[3]);
        const auto risk = quantforge::calculate_risk(input);
        try {
            publish(argv[3], argv[5], report_json(input, risk));
        } catch (const std::runtime_error& error) {
            return fail(5, "output_error", error.what());
        }
    } catch (const simdjson::simdjson_error& error) {
        return fail(3, "invalid_input", error.what());
    } catch (const std::invalid_argument& error) {
        return fail(3, "invalid_input", error.what());
    } catch (const quantforge::CalculationError& error) {
        return fail(4, "calculation_error", error.what());
    }
    return 0;
}
