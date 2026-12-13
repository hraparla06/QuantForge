#pragma once

#include <array>
#include <cstdint>

namespace quantforge::detail {

inline constexpr auto rng_version = "philox4x32-10-box-muller-v1";

std::array<std::uint32_t, 4> philox(std::array<std::uint32_t, 4> counter,
                                    std::array<std::uint32_t, 2> key);
std::array<double, 4> normals(std::uint64_t seed, std::uint32_t path,
                              std::uint32_t step, std::uint32_t block);

}  // namespace quantforge::detail
