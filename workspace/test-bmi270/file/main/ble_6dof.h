#pragma once

#include <stdbool.h>

#ifdef __cplusplus
extern "C" {
#endif

void ble_6dof_init(void);
void ble_6dof_send_json(const char *json);
bool ble_6dof_connected(void);
bool ble_6dof_notifications_enabled(void);

#ifdef __cplusplus
}
#endif
