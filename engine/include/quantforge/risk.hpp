#pragma once

#include <optional>
#include <stdexcept>
#include <string>
#include <vector>

namespace quantforge {

using Matrix = std::vector<std::vector<double>>;

struct RiskInput {
    std::vector<std::string> instrument_ids;
    std::vector<std::string> dates;
    Matrix prices;
    std::vector<double> weights;
    double confidence = 0.95;
    double annual_risk_free_rate = 0;
};

struct RiskResult {
    Matrix asset_simple_returns;
    Matrix asset_log_returns;
    std::vector<double> portfolio_simple_returns;
    std::vector<double> portfolio_log_returns;
    Matrix covariance;
    std::vector<std::vector<std::optional<double>>> correlation;
    double annualized_volatility = 0;
    double max_drawdown = 0;
    double historical_var = 0;
    double historical_es = 0;
    std::optional<double> annualized_sharpe;
    std::vector<double> annualized_risk_contributions;
};

class CalculationError : public std::runtime_error {
public:
    using std::runtime_error::runtime_error;
};

RiskResult calculate_risk(const RiskInput& input);

}  // namespace quantforge
