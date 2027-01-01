idf_component_register(
    SRCS "bmi270.c" "bmi2.c"
    INCLUDE_DIRS "."
)

# Vendored Bosch SensorAPI (BSD-3-Clause): third-party warnings must not
# break the IDF build, which compiles with -Werror.
target_compile_options(${COMPONENT_LIB} PRIVATE -Wno-error)
