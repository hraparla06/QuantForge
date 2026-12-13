# 0006 Native builds and concurrency

Use CMake and CTest for a serial C++20 baseline. The installed Apple Clang 15 toolchain passed a basic C++20 check and rejected std::jthread and std::stop_token. Validate a newer arm64 compiler and standard library before Stage 2. Use bounded workers and deterministic work partitioning with one CPU budget across jobs.

OpenMP adds runtime and compiler requirements and leaves deterministic reductions and cancellation to the application. Joined std::thread workers with cooperative stop are a fallback if a portable jthread toolchain is unavailable.
