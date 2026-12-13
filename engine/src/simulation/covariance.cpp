#include "covariance.hpp"

#include <algorithm>
#include <cmath>
#include <numeric>
#include <stdexcept>

namespace quantforge::detail {

CovarianceFactor factor_covariance(const std::vector<std::vector<double>>& covariance) {
    const auto n = covariance.size();
    auto residual = covariance;
    double scale = 0;
    for (const auto& row : residual) {
        if (row.size() != n) {
            throw std::invalid_argument("Covariance must be square");
        }
        for (double cell : row) {
            if (!std::isfinite(cell)) {
                throw std::invalid_argument("Covariance must be finite");
            }
            scale = std::max(scale, std::abs(cell));
        }
    }
    const double tolerance = scale * 1e-12;
    for (std::size_t i = 0; i < n; ++i) {
        for (std::size_t j = 0; j < i; ++j) {
            if (std::abs(residual[i][j] - residual[j][i]) > tolerance) {
                throw std::invalid_argument("Covariance must be symmetric");
            }
            residual[i][j] = residual[j][i] = std::midpoint(residual[i][j], residual[j][i]);
        }
    }
    CovarianceFactor factor{std::vector(n, std::vector<double>()), 0, 0};
    // Factor positive pivots only. A small pivot is acceptable only when the
    // entire unfactored residual is negligible, including off-diagonal terms.
    for (std::size_t column = 0; column < n; ++column) {
        std::size_t pivot = 0;
        for (std::size_t i = 1; i < n; ++i) {
            if (residual[i][i] > residual[pivot][pivot]) {
                pivot = i;
            }
        }
        if (residual[pivot][pivot] <= tolerance) {
            break;
        }
        const double root = std::sqrt(residual[pivot][pivot]);
        for (std::size_t i = 0; i < n; ++i) {
            factor.rows[i].push_back(i == pivot ? root : residual[i][pivot] / root);
        }
        for (std::size_t i = 0; i < n; ++i) {
            for (std::size_t j = 0; j <= i; ++j) {
                const double value = i == pivot || j == pivot ? 0 :
                    std::fma(-factor.rows[i].back(), factor.rows[j].back(), residual[i][j]);
                if (!std::isfinite(value)) {
                    throw std::invalid_argument("Unrepresentable covariance factor");
                }
                residual[i][j] = residual[j][i] = value;
            }
        }
        ++factor.rank;
    }
    for (std::size_t i = 0; i < n; ++i) {
        for (std::size_t j = 0; j < n; ++j) {
            double error = covariance[i][j];
            for (std::size_t k = 0; k < factor.rank; ++k) {
                error = std::fma(-factor.rows[i][k], factor.rows[j][k], error);
            }
            factor.residual = std::max(factor.residual, std::abs(error));
        }
    }
    if (factor.residual > tolerance) {
        throw std::invalid_argument("Covariance is not positive semidefinite within tolerance");
    }
    return factor;
}

}  // namespace quantforge::detail
