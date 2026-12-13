#pragma once

#include <cstddef>
#include <vector>

namespace quantforge::detail {

struct CovarianceFactor {
    std::vector<std::vector<double>> rows;
    std::size_t rank;
    double residual;
};

CovarianceFactor factor_covariance(const std::vector<std::vector<double>>& covariance);

}  // namespace quantforge::detail
