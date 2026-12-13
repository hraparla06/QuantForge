#pragma once

#include <atomic>
#include <cstdint>
#include <functional>

namespace quantforge::detail {

using StopRequested = std::function<bool()>;
using WorkChunk = std::function<void(std::uint32_t worker, std::uint32_t begin,
                                    std::uint32_t end, const StopRequested& stop)>;

std::uint32_t effective_workers(std::uint32_t paths, std::uint32_t requested);
void run_chunks(std::uint32_t paths, std::uint32_t workers,
                const std::atomic<bool>* cancel, const WorkChunk& work);

}  // namespace quantforge::detail
