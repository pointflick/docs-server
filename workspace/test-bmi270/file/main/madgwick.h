#pragma once

#include <stdbool.h>

#ifdef __cplusplus
extern "C" {
#endif

void madgwick_reset(void);
void madgwick_set_rate_hz(float rate_hz);

/* Gyroscope in DEGREES/SECOND; accelerometer in g. dt in seconds. */
void madgwick_update_dps(float gx_dps, float gy_dps, float gz_dps,
                         float ax_g, float ay_g, float az_g, float dt_s);

/* orientation[4] = quaternion [w,x,y,z], sensor-to-world. */
void madgwick_get_quaternion(float orientation[4]);

/* Unit vector in sensor body frame pointing toward world +Z at rest. */
void madgwick_get_gravity_up_body(float gravity_up_body[3]);

#ifdef __cplusplus
}
#endif
