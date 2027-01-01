idf_component_register(
    SRCS "main.c" "madgwick.c" "ble_6dof.c"
    INCLUDE_DIRS "."
    REQUIRES console esp_timer esp_driver_i2c esp_driver_gpio bmi270 bt nvs_flash
)
