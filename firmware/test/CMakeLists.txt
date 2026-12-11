# Runs on a computer, without ESP-IDF: cmake -S test -B build/test
cmake_minimum_required(VERSION 3.22)
project(ventvigil_firmware_tests CXX)

set(CMAKE_CXX_STANDARD 17)
set(CMAKE_CXX_STANDARD_REQUIRED ON)
set(CMAKE_CXX_EXTENSIONS OFF)

include(FetchContent)
FetchContent_Declare(googletest URL https://github.com/google/googletest/archive/refs/tags/v1.17.0.tar.gz)
FetchContent_MakeAvailable(googletest)

set(CORE ${CMAKE_CURRENT_SOURCE_DIR}/../components/core)
add_executable(core_test core_test.cpp ${CORE}/reading.cpp ${CORE}/outbox.cpp ${CORE}/sensors.cpp
    ${CORE}/version.cpp)
target_include_directories(core_test PRIVATE ${CORE}/include)
target_compile_options(core_test PRIVATE -Wall -Wextra -Wconversion -Werror --coverage -fsanitize=address,undefined)
target_link_options(core_test PRIVATE --coverage -fsanitize=address,undefined)
target_link_libraries(core_test PRIVATE GTest::gtest_main)

enable_testing()
include(GoogleTest)
gtest_discover_tests(core_test)
