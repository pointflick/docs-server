/* Madgwick IMU orientation filter (accelerometer + gyroscope; no magnetometer).
 *
 * Based on MadgwickAHRS.updateIMU (Sebastian Madgwick, x-io Technologies).
 * Gyroscope input degrees/second, accelerometer unit-normalised inside update.
 * Output quaternion q=[w,x,y,z] sensor-to-world. Gravity output is derived
 * by rotating world +Z into sensor body frame. NOT absolute yaw without an
 * external heading reference; drift remains. No world translation.
 */

#include "madgwick.h"

#include <math.h>
#include <string.h>

static float q0 = 1.0f, q1 = 0.0f, q2 = 0.0f, q3 = 0.0f;
static float beta = 0.1f;             /* 2 * proportional gain */
static float inv_sample_freq = 1.0f / 50.0f;

static float inv_sqrt(float x) {
    if (x <= 1e-12f) return 0.0f;
    return 1.0f / sqrtf(x);
}

void madgwick_reset(void) {
    q0 = 1.0f;
    q1 = q2 = q3 = 0.0f;
}

void madgwick_set_rate_hz(float rate_hz) {
    if (rate_hz < 1.0f) rate_hz = 1.0f;
    inv_sample_freq = 1.0f / rate_hz;
}

void madgwick_update_dps(float gx_dps, float gy_dps, float gz_dps,
                         float ax_g, float ay_g, float az_g, float dt_s) {
    float recip_norm;
    float s0, s1, s2, s3;
    float q_dot1, q_dot2, q_dot3, q_dot4;
    float _2q0, _2q1, _2q2, _2q3, _4q0, _4q1, _4q2, _8q1, _8q2;
    float q0q0, q1q1, q2q2, q3q3;

    const float dt = (dt_s > 1e-5f && dt_s < 0.2f) ? dt_s : inv_sample_freq;
    const float gx = gx_dps * 0.01745329252f;
    const float gy = gy_dps * 0.01745329252f;
    const float gz = gz_dps * 0.01745329252f;

    /* Rate of change of quaternion from gyroscope. */
    q_dot1 = 0.5f * (-q1 * gx - q2 * gy - q3 * gz);
    q_dot2 = 0.5f * (q0 * gx + q2 * gz - q3 * gy);
    q_dot3 = 0.5f * (q0 * gy - q1 * gz + q3 * gx);
    q_dot4 = 0.5f * (q0 * gz + q1 * gy - q2 * gx);

    /* Accelerometer feedback when measurement valid. */
    if (!(ax_g == 0.0f && ay_g == 0.0f && az_g == 0.0f)) {
        float ax = ax_g;
        float ay = ay_g;
        float az = az_g;

        recip_norm = inv_sqrt(ax * ax + ay * ay + az * az);
        if (recip_norm > 0.0f) {
            ax *= recip_norm;
            ay *= recip_norm;
            az *= recip_norm;

            _2q0 = 2.0f * q0;
            _2q1 = 2.0f * q1;
            _2q2 = 2.0f * q2;
            _2q3 = 2.0f * q3;
            _4q0 = 4.0f * q0;
            _4q1 = 4.0f * q1;
            _4q2 = 4.0f * q2;
            _8q1 = 8.0f * q1;
            _8q2 = 8.0f * q2;
            q0q0 = q0 * q0;
            q1q1 = q1 * q1;
            q2q2 = q2 * q2;
            q3q3 = q3 * q3;

            /* Gradient-descent corrective step. */
            s0 = _4q0 * q2q2 + _2q2 * ax + _4q0 * q1q1 - _2q1 * ay;
            s1 = _4q1 * q3q3 - _2q3 * ax + 4.0f * q0q0 * q1 - _2q0 * ay - _4q1 + _8q1 * q1q1 + _8q1 * q2q2 + _4q1 * az;
            s2 = 4.0f * q0q0 * q2 + _2q0 * ax + _4q2 * q3q3 - _2q3 * ay - _4q2 + _8q2 * q1q1 + _8q2 * q2q2 + _4q2 * az;
            s3 = 4.0f * q1q1 * q3 - _2q1 * ax + 4.0f * q2q2 * q3 - _2q2 * ay;

            recip_norm = inv_sqrt(s0 * s0 + s1 * s1 + s2 * s2 + s3 * s3);
            if (recip_norm > 0.0f) {
                s0 *= recip_norm;
                s1 *= recip_norm;
                s2 *= recip_norm;
                s3 *= recip_norm;
                q_dot1 -= beta * s0;
                q_dot2 -= beta * s1;
                q_dot3 -= beta * s2;
                q_dot4 -= beta * s3;
            }
        }
    }

    /* Integrate + normalise. dt arg preferred; inv_sample_freq fallback. */
    q0 += q_dot1 * dt;
    q1 += q_dot2 * dt;
    q2 += q_dot3 * dt;
    q3 += q_dot4 * dt;

    recip_norm = inv_sqrt(q0 * q0 + q1 * q1 + q2 * q2 + q3 * q3);
    if (recip_norm > 0.0f) {
        q0 *= recip_norm;
        q1 *= recip_norm;
        q2 *= recip_norm;
        q3 *= recip_norm;
    } else {
        madgwick_reset();
    }
}

void madgwick_get_quaternion(float orientation[4]) {
    orientation[0] = q0;
    orientation[1] = q1;
    orientation[2] = q2;
    orientation[3] = q3;
}

static void cross3(const float a[3], const float b[3], float out[3]) {
    out[0] = a[1] * b[2] - a[2] * b[1];
    out[1] = a[2] * b[0] - a[0] * b[2];
    out[2] = a[0] * b[1] - a[1] * b[0];
}

static void quat_rotate(const float q[4], const float v[3], float out[3]) {
    const float xyz[3] = {q[1], q[2], q[3]};
    float t[3];
    float c[3];
    float tmp[3];
    float result[3];
    cross3(xyz, v, tmp);
    t[0] = 2.0f * tmp[0];
    t[1] = 2.0f * tmp[1];
    t[2] = 2.0f * tmp[2];
    cross3(xyz, t, c);
    result[0] = v[0] + q[0] * t[0] + c[0];
    result[1] = v[1] + q[0] * t[1] + c[1];
    result[2] = v[2] + q[0] * t[2] + c[2];
    out[0] = result[0];
    out[1] = result[1];
    out[2] = result[2];
}

static void quat_rotate_inverse(const float q[4], const float v[3], float out[3]) {
    const float conjugate[4] = {q[0], -q[1], -q[2], -q[3]};
    quat_rotate(conjugate, v, out);
}

void madgwick_get_gravity_up_body(float gravity_up_body[3]) {
    const float q[4] = {q0, q1, q2, q3};
    const float world_up[3] = {0.0f, 0.0f, 1.0f};
    quat_rotate_inverse(q, world_up, gravity_up_body);
}
