#include "options_cli.hpp"
#include "risk_cli.hpp"
#include "simulation_cli.hpp"

#include <iostream>
#include <string_view>

int main(int argc, char* argv[]) {
    if (argc == 2 && std::string_view(argv[1]) == "--version") {
        std::cout << "quantforge-engine 0.0.0\n";
        return 0;
    }

    if (argc > 1 && std::string_view(argv[1]) == "risk") {
        return run_risk_cli(argc, argv);
    }

    if (argc > 1 && std::string_view(argv[1]) == "simulate") {
        return run_simulation_cli(argc, argv);
    }

    if (argc > 1 && std::string_view(argv[1]) == "option") {
        return run_options_cli(argc, argv);
    }

    std::cerr << "Usage: quantforge-engine --version\n";
    return 2;
}
