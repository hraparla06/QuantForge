# Native release checks

- Add an opt-in AddressSanitizer and UndefinedBehaviorSanitizer CMake build for
  Clang and GCC in `engine/CMakeLists.txt`. Apply instrumentation before target
  declaration so numerical libraries and test executables are both covered.
- Add `make test-sanitizers` in `Makefile`. Use a separate Debug build directory,
  run the existing CTest suite, and make sanitizer violations fail the run.
- Run the target locally and in the existing Linux CI workflow with Eigen
  required. Confirm sanitizer flags on the compile and link commands.
- Record the tested compiler, covariance path, and commands in the release
  documentation. Keep tests and documentation in two commits.
