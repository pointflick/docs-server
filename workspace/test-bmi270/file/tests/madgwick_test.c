#include <math.h>
#include <stdio.h>
#include "madgwick.h"

int main(void) {
    madgwick_reset();
    madgwick_set_rate_hz(50.0f);
    for (int i = 0; i < 500; i++) {
        madgwick_update_dps(0.0f, 0.0f, 0.0f, 0.0f, 0.0f, 1.0f, 0.02f);
    }
    float q[4]; float g[3];
    madgwick_get_quaternion(q);
    madgwick_get_gravity_up_body(g);
    printf("rest q=%.5f %.5f %.5f %.5f gravity=%.5f %.5f %.5f\n",
           q[0], q[1], q[2], q[3], g[0], g[1], g[2]);
    const float norm = sqrtf(q[0]*q[0]+q[1]*q[1]+q[2]*q[2]+q[3]*q[3]);
    const float gnorm = sqrtf(g[0]*g[0]+g[1]*g[1]+g[2]*g[2]);
    if (fabsf(norm - 1.0f) > 1e-4f || fabsf(gnorm - 1.0f) > 1e-4f) return 2;
    if (fabsf(g[2] - 1.0f) > 1e-3f || fabsf(q[0] - 1.0f) > 1e-3f) return 3;
    return 0;
}
