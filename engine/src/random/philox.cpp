#include "philox.hpp"

#include <cmath>
#include <numbers>

namespace quantforge::detail {

std::array<std::uint32_t, 4> philox(std::array<std::uint32_t, 4> counter,
                                    std::array<std::uint32_t, 2> key) {
    // Philox4x32 from Salmon et al., Parallel Random Numbers, SC 2011.
    for (int round = 0; round < 10; ++round) {
        const auto first = std::uint64_t{0xd2511f53} * counter[0];
        const auto second = std::uint64_t{0xcd9e8d57} * counter[2];
        counter = {static_cast<std::uint32_t>(second >> 32) ^ counter[1] ^ key[0],
                   static_cast<std::uint32_t>(second),
                   static_cast<std::uint32_t>(first >> 32) ^ counter[3] ^ key[1],
                   static_cast<std::uint32_t>(first)};
        key[0] += 0x9e3779b9;
        key[1] += 0xbb67ae85;
    }
    return counter;
}

std::array<double, 4> normals(std::uint64_t seed, std::uint32_t path,
                              std::uint32_t step, std::uint32_t block) {
    const auto draw = philox({path, step, block, 0},
                             {static_cast<std::uint32_t>(seed),
                              static_cast<std::uint32_t>(seed >> 32)});
    std::array<double, 4> result{};
    for (std::size_t i = 0; i < draw.size(); i += 2) {
        const double radius = std::sqrt(-2 * std::log((draw[i] + 0.5) * 0x1p-32));
        const double angle = 2 * std::numbers::pi * ((draw[i + 1] + 0.5) * 0x1p-32);
        result[i] = radius * std::cos(angle);
        result[i + 1] = radius * std::sin(angle);
    }
    return result;
}

std::uint32_t block_start(std::uint64_t seed, std::uint32_t path,
                          std::uint32_t step, std::uint32_t choices) {
    // Multiply-high bounded sampling with rejection removes modulo bias.
    const std::uint32_t threshold = (0u - choices) % choices;
    const std::array key{static_cast<std::uint32_t>(seed),
                         static_cast<std::uint32_t>(seed >> 32)};
    for (std::uint32_t attempt = 0;; ++attempt) {
        const std::uint64_t mapped =
            static_cast<std::uint64_t>(philox({path, step, attempt, 1}, key)[0]) * choices;
        if (static_cast<std::uint32_t>(mapped) >= threshold) {
            return static_cast<std::uint32_t>(mapped >> 32);
        }
    }
}

}  // namespace quantforge::detail
