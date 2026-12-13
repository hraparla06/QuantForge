#pragma once

#include <array>
#include <cstdint>

namespace quantforge::detail {

std::array<std::uint32_t, 4> philox(std::array<std::uint32_t, 4> counter,
                                    std::array<std::uint32_t, 2> key);
std::array<double, 4> normals(std::uint64_t seed, std::uint32_t path,
                              std::uint32_t step, std::uint32_t block);

std::uint32_t block_start(std::uint64_t seed, std::uint32_t path,
                          std::uint32_t step, std::uint32_t choices);

}  // namespace quantforge::detail
