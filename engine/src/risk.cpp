#include "quantforge/risk.hpp"

#include <algorithm>
#include <charconv>
#include <chrono>
#include <cmath>
#include <numeric>
#include <string_view>
#include <unordered_set>

#ifdef QF_USE_EIGEN
#include <Eigen/Core>
#endif

namespace quantforge {
namespace {

// Neumaier summation preserves small terms between offsetting contributions.
class AccurateSum {
public:
    void add(double term) {
        const double next = sum_ + term;
        correction_ += std::abs(sum_) >= std::abs(term)
            ? (sum_ - next) + term : (term - next) + sum_;
        sum_ = next;
    }

    double value() const { return sum_ + correction_; }

private:
    double sum_ = 0;
    double correction_ = 0;
};

void require(bool condition, const char* message) {
    if (!condition) {
        throw std::invalid_argument(message);
    }
}

bool valid_date(std::string_view date) {
    if (date.size() != 10 || date[4] != '-' || date[7] != '-') {
        return false;
    }
    for (std::size_t i = 0; i < date.size(); ++i) {
        if (i != 4 && i != 7 && (date[i] < '0' || date[i] > '9')) {
            return false;
        }
    }
    int year = 0;
    unsigned month = 0;
    unsigned day = 0;
    std::from_chars(date.data(), date.data() + 4, year);
    std::from_chars(date.data() + 5, date.data() + 7, month);
    std::from_chars(date.data() + 8, date.data() + 10, day);
    return year > 0 && std::chrono::year_month_day{
        std::chrono::year{year}, std::chrono::month{month}, std::chrono::day{day}}.ok();
}

void validate(const RiskInput& input) {
    const auto assets = input.instrument_ids.size();
    require(assets > 0 && assets <= 128, "Expected 1 to 128 instruments");
    std::unordered_set<std::string> unique_ids;
    for (const auto& id : input.instrument_ids) {
        require(!id.empty() && unique_ids.insert(id).second, "Invalid instrument IDs");
    }
    require(input.dates.size() >= 3 && input.dates.size() == input.prices.size(),
            "Expected at least three aligned observations");
    for (std::size_t row = 0; row < input.dates.size(); ++row) {
        require(valid_date(input.dates[row]) &&
                    (row == 0 || input.dates[row - 1] < input.dates[row]),
                "Invalid observation dates");
        require(input.prices[row].size() == assets, "Price row has the wrong width");
        for (double price : input.prices[row]) {
            require(std::isfinite(price) && price > 0, "Expected finite positive prices");
        }
    }
    require(input.weights.size() == assets, "Weights have the wrong width");
    AccurateSum weight_sum;
    for (double weight : input.weights) {
        require(std::isfinite(weight) && weight >= 0 && weight <= 1 + 1e-10,
                "Invalid portfolio weight");
        weight_sum.add(weight);
    }
    require(std::abs(weight_sum.value() - 1) <= 1e-10, "Weights must sum to one");
    require(input.confidence > 0 && input.confidence < 1, "Invalid confidence");
    require(std::isfinite(input.annual_risk_free_rate) && input.annual_risk_free_rate > -1,
            "Invalid risk-free rate");
}

double finite(double value) {
    if (!std::isfinite(value)) {
        throw CalculationError("Nonfinite risk calculation");
    }
    return value;
}

double mean(const std::vector<double>& series) {
    // Shift by the first observation to keep exactly constant series centered at zero.
    const double origin = series.front();
    AccurateSum offset;
    for (double value : series) {
        offset.add((value - origin) / static_cast<double>(series.size()));
    }
    return finite(origin + offset.value());
}

void center(std::vector<double>& series, double average) {
    for (auto& value : series) {
        value = finite(value - average);
    }
}

double covariance(const std::vector<double>& a, const std::vector<double>& b) {
#ifdef QF_USE_EIGEN
    const auto n = static_cast<Eigen::Index>(a.size());
    const Eigen::Map<const Eigen::VectorXd> left(a.data(), n);
    const Eigen::Map<const Eigen::VectorXd> right(b.data(), n);
    const double sum = left.dot(right);
#else
    const double sum = std::inner_product(a.begin(), a.end(), b.begin(), 0.0);
#endif
    return finite(sum / static_cast<double>(a.size() - 1));
}

void historical_tail(RiskResult& result, double confidence) {
    std::vector<double> losses;
    losses.reserve(result.portfolio_simple_returns.size());
    for (double value : result.portfolio_simple_returns) {
        losses.push_back(-value);
    }
    std::sort(losses.begin(), losses.end());
    const auto rank = static_cast<std::size_t>(
        std::max(1.0, std::ceil(confidence * static_cast<double>(losses.size()))));
    result.historical_var = losses[rank - 1];
    const double tail = (1 - confidence) * static_cast<double>(losses.size());
    const auto full = static_cast<std::size_t>(tail);
    double es = 0;
    for (std::size_t i = 0; i < full; ++i) {
        es += losses[losses.size() - 1 - i] / tail;
    }
    if (full < losses.size()) {
        es += losses[losses.size() - 1 - full] * ((tail - full) / tail);
    }
    result.historical_es = finite(es);
}

}  // namespace

RiskResult calculate_risk(const RiskInput& input) {
    validate(input);
    const auto assets = input.instrument_ids.size();
    const auto periods = input.dates.size() - 1;
    RiskResult result;
    result.asset_simple_returns.assign(periods, std::vector<double>(assets));
    result.asset_log_returns = result.asset_simple_returns;
    result.portfolio_simple_returns.reserve(periods);
    result.portfolio_log_returns.reserve(periods);
    Matrix centered_assets(assets, std::vector<double>(periods));
    double wealth = 0;
    double peak = 0;

    for (std::size_t period = 0; period < periods; ++period) {
        for (std::size_t asset = 0; asset < assets; ++asset) {
            const double previous = input.prices[period][asset];
            const double current = input.prices[period + 1][asset];
            const double simple = finite((current - previous) / previous);
            result.asset_simple_returns[period][asset] = simple;
            result.asset_log_returns[period][asset] = std::log(current) - std::log(previous);
            centered_assets[asset][period] = simple;
        }
        AccurateSum weighted_returns;
        for (std::size_t asset = 0; asset < assets; ++asset) {
            weighted_returns.add(result.asset_simple_returns[period][asset] * input.weights[asset]);
        }
        const double portfolio = finite(weighted_returns.value());
        const double log_return = finite(std::log1p(portfolio));
        result.portfolio_simple_returns.push_back(portfolio);
        result.portfolio_log_returns.push_back(log_return);
        wealth = finite(wealth + log_return);
        peak = std::max(peak, wealth);
        result.max_drawdown = std::max(result.max_drawdown, -std::expm1(wealth - peak));
    }

    auto centered_portfolio = result.portfolio_simple_returns;
    const double average = mean(centered_portfolio);
    center(centered_portfolio, average);
    for (auto& series : centered_assets) {
        center(series, mean(series));
    }

    result.covariance.assign(assets, std::vector<double>(assets));
    result.correlation.assign(assets, std::vector<std::optional<double>>(assets));
    std::vector<double> deviations(assets);
    for (std::size_t i = 0; i < assets; ++i) {
        for (std::size_t j = 0; j <= i; ++j) {
            const double value = covariance(centered_assets[i], centered_assets[j]);
            result.covariance[i][j] = result.covariance[j][i] = value;
        }
        deviations[i] = std::sqrt(result.covariance[i][i]);
    }
    for (std::size_t i = 0; i < assets; ++i) {
        for (std::size_t j = 0; j <= i; ++j) {
            if (deviations[i] > 0 && deviations[j] > 0) {
                const double value = finite((result.covariance[i][j] / deviations[i]) /
                                            deviations[j]);
                result.correlation[i][j] = result.correlation[j][i] =
                    std::clamp(value, -1.0, 1.0);
            }
        }
    }

    const double sigma = std::sqrt(covariance(centered_portfolio, centered_portfolio));
    const double scale = std::sqrt(252.0);
    result.annualized_volatility = finite(sigma * scale);
    result.annualized_risk_contributions.resize(assets);
    if (sigma > 0) {
        const double daily_rate = std::expm1(std::log1p(input.annual_risk_free_rate) / 252);
        result.annualized_sharpe = finite((average - daily_rate) / sigma * scale);
        for (std::size_t i = 0; i < assets; ++i) {
            const double exposure = covariance(centered_assets[i], centered_portfolio) / sigma;
            result.annualized_risk_contributions[i] = finite(scale * input.weights[i] * exposure);
        }
    }
    historical_tail(result, input.confidence);
    return result;
}

}  // namespace quantforge
