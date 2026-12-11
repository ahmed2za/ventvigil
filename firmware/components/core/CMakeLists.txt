# Plain C++, no ESP-IDF headers: test/ builds the same files on a computer.
idf_component_register(SRCS "reading.cpp" "outbox.cpp" "sensors.cpp" "version.cpp" INCLUDE_DIRS "include")
