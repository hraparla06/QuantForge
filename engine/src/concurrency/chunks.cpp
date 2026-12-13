#include "chunks.hpp"

#include "quantforge/simulation.hpp"

#include <algorithm>
#include <exception>
#include <mutex>
#include <thread>
#include <vector>

namespace quantforge::detail {
namespace {

constexpr std::uint32_t chunk_size = 64;

}  // namespace

std::uint32_t effective_workers(std::uint32_t paths, std::uint32_t requested) {
    if (requested == 0 || requested > 64 || paths == 0) {
        throw std::invalid_argument("Expected at least one path and 1 to 64 workers");
    }
    const auto hardware = std::max(1u, std::thread::hardware_concurrency());
    return std::min({requested, hardware, 1 + (paths - 1) / chunk_size});
}

void run_chunks(std::uint32_t paths, std::uint32_t requested,
                const std::atomic<bool>* cancel, const WorkChunk& work) {
    const auto workers = effective_workers(paths, requested);
    std::atomic<std::uint64_t> next{0};
    std::atomic<bool> failed{false};
    std::atomic<bool> cancelled{false};
    std::exception_ptr error;
    std::mutex error_mutex;
    const StopRequested stop = [&] {
        if (cancel && cancel->load(std::memory_order_relaxed)) {
            cancelled.store(true, std::memory_order_relaxed);
        }
        return failed.load(std::memory_order_relaxed) || cancelled.load(std::memory_order_relaxed);
    };
    auto consume = [&](std::uint32_t worker) {
        try {
            while (!stop()) {
                const auto begin = next.fetch_add(chunk_size, std::memory_order_relaxed);
                if (begin >= paths) {
                    break;
                }
                const auto end = std::min<std::uint64_t>(begin + chunk_size, paths);
                work(worker, static_cast<std::uint32_t>(begin),
                     static_cast<std::uint32_t>(end), stop);
            }
        } catch (...) {
            std::lock_guard lock(error_mutex);
            if (!error) {
                error = std::current_exception();
            }
            failed.store(true, std::memory_order_relaxed);
        }
    };
    if (workers == 1) {
        consume(0);
    } else {
#if defined(__cpp_lib_jthread) && __cpp_lib_jthread >= 201911L
        std::vector<std::jthread> pool;
#else
        std::vector<std::thread> pool;
#endif
        pool.reserve(workers - 1);
        try {
            for (std::uint32_t worker = 1; worker < workers; ++worker) {
                pool.emplace_back(consume, worker);
            }
        } catch (...) {
            failed.store(true, std::memory_order_relaxed);
            for (auto& thread : pool) {
                thread.join();
            }
            throw;
        }
        consume(0);
        for (auto& thread : pool) {
            thread.join();
        }
    }
    if (error) {
        std::rethrow_exception(error);
    }
    if (stop()) {
        throw SimulationCancelled();
    }
}

}  // namespace quantforge::detail
