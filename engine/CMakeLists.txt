cmake_minimum_required(VERSION 3.25)
project(QuantForgeEngine VERSION 0.0.0 LANGUAGES CXX)

option(QF_SANITIZERS "Enable address and undefined behavior sanitizers" OFF)
if(QF_SANITIZERS)
    if(NOT CMAKE_CXX_COMPILER_ID MATCHES "^(AppleClang|Clang|GNU)$")
        message(FATAL_ERROR "QF_SANITIZERS requires Clang or GCC")
    endif()
    add_compile_options(-fsanitize=address,undefined -fno-sanitize-recover=all -fno-omit-frame-pointer)
    add_link_options(-fsanitize=address,undefined)
endif()

find_package(simdjson CONFIG REQUIRED)
if(simdjson_VERSION VERSION_LESS 3.6)
    message(FATAL_ERROR "simdjson 3.6 or newer is required")
endif()
option(QF_REQUIRE_EIGEN "Fail configuration if the Eigen covariance path is unavailable" OFF)
if(QF_REQUIRE_EIGEN)
    find_package(Eigen3 3.4 CONFIG REQUIRED)
else()
    find_package(Eigen3 3.4 CONFIG QUIET)
endif()

add_library(quantforge-risk STATIC src/risk.cpp)
target_include_directories(quantforge-risk PUBLIC include)
target_compile_features(quantforge-risk PUBLIC cxx_std_20)
set_target_properties(quantforge-risk PROPERTIES CXX_EXTENSIONS OFF)
if(Eigen3_FOUND)
    target_link_libraries(quantforge-risk PRIVATE Eigen3::Eigen)
    target_compile_definitions(quantforge-risk PRIVATE QF_USE_EIGEN)
    message(STATUS "QuantForge covariance: Eigen")
else()
    message(STATUS "QuantForge covariance: scalar fallback (Eigen3 unavailable)")
endif()

add_executable(quantforge-engine src/main.cpp src/risk_cli.cpp src/simulation_cli.cpp src/options_cli.cpp)
target_link_libraries(quantforge-engine PRIVATE quantforge-risk simdjson::simdjson)
# An in-place package upgrade can change the ABI without changing the include
# path. Track the resolved package in compile flags as well as the link line.
target_compile_definitions(quantforge-engine PRIVATE
    "QF_SIMDJSON_PACKAGE_VERSION=\"${simdjson_VERSION}\""
    "QF_SIMDJSON_LIBRARY=\"$<TARGET_FILE:simdjson::simdjson>\"")
set_target_properties(quantforge-engine PROPERTIES CXX_EXTENSIONS OFF)

find_package(Threads REQUIRED)
add_library(quantforge-simulation STATIC
    src/concurrency/chunks.cpp src/random/philox.cpp src/simulation/covariance.cpp src/simulation/gbm.cpp)
target_include_directories(quantforge-simulation PUBLIC include PRIVATE src/random src/concurrency)
target_link_libraries(quantforge-simulation PRIVATE Threads::Threads)
target_compile_features(quantforge-simulation PUBLIC cxx_std_20)
set_target_properties(quantforge-simulation PROPERTIES CXX_EXTENSIONS OFF)


add_executable(quantforge-simulation-benchmark benchmarks/simulation_benchmark.cpp)
target_link_libraries(quantforge-simulation-benchmark PRIVATE quantforge-simulation)

add_library(quantforge-options STATIC src/options.cpp)
target_include_directories(quantforge-options PUBLIC include PRIVATE src/random)
target_compile_features(quantforge-options PUBLIC cxx_std_20)
set_target_properties(quantforge-options PROPERTIES CXX_EXTENSIONS OFF)
target_link_libraries(quantforge-options PRIVATE quantforge-simulation)
target_link_libraries(quantforge-engine PRIVATE quantforge-options)

include(CTest)
if(BUILD_TESTING)
    add_test(NAME engine_version COMMAND "${CMAKE_COMMAND}"
        "-DENGINE=$<TARGET_FILE:quantforge-engine>"
        -P "${CMAKE_CURRENT_SOURCE_DIR}/tests/version.cmake")
    add_executable(engine-risk-test tests/risk_test.cpp)
    target_link_libraries(engine-risk-test PRIVATE quantforge-risk)
    add_test(NAME engine_risk COMMAND engine-risk-test)
    add_executable(engine-simulation-test tests/simulation_test.cpp)
    target_include_directories(engine-simulation-test PRIVATE src/random)
    target_link_libraries(engine-simulation-test PRIVATE quantforge-simulation)
    add_test(NAME engine_simulation COMMAND engine-simulation-test)
    add_executable(engine-parallel-test tests/parallel_simulation_test.cpp)
    target_include_directories(engine-parallel-test PRIVATE src/concurrency)
    target_link_libraries(engine-parallel-test PRIVATE quantforge-simulation)
    add_test(NAME engine_parallel COMMAND engine-parallel-test)
    add_executable(engine-option-test tests/option_test.cpp)
    target_link_libraries(engine-option-test PRIVATE quantforge-options)
    add_test(NAME engine_options COMMAND engine-option-test)
endif()
