execute_process(COMMAND "${ENGINE}" --version RESULT_VARIABLE status
    OUTPUT_VARIABLE output ERROR_VARIABLE error)
if(NOT status STREQUAL "0" OR NOT output STREQUAL "quantforge-engine 0.0.0\n"
   OR NOT error STREQUAL "")
    message(FATAL_ERROR "Unexpected version response: ${status} ${output} ${error}")
endif()

execute_process(COMMAND "${ENGINE}" --invalid RESULT_VARIABLE status
    OUTPUT_VARIABLE output ERROR_VARIABLE error)
if(NOT status STREQUAL "2" OR NOT output STREQUAL ""
   OR NOT error STREQUAL "Usage: quantforge-engine --version\n")
    message(FATAL_ERROR "Unexpected argument response: ${status} ${output} ${error}")
endif()
