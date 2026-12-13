cmake_minimum_required(VERSION 3.25)
project(QuantForgeEngine VERSION 0.0.0 LANGUAGES CXX)

add_executable(quantforge-engine src/main.cpp)
target_compile_features(quantforge-engine PRIVATE cxx_std_20)
set_target_properties(quantforge-engine PROPERTIES CXX_EXTENSIONS OFF)

include(CTest)
if(BUILD_TESTING)
    add_test(NAME engine_version COMMAND "${CMAKE_COMMAND}"
        "-DENGINE=$<TARGET_FILE:quantforge-engine>"
        -P "${CMAKE_CURRENT_SOURCE_DIR}/tests/version.cmake")
endif()
