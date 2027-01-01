#pragma once
#include <stdint.h>
#include "sl_bt_api.h"   // Gecko SDK Bluetooth (required Studio component)

// Test selector is generated per build by scripts/build-flash.ps1 into
// ring_test_cfg.h (keeps RING_TEST_ID out of the .slcp so slc generate can
// be cached across test switches). Fallback: default test 1.
#if defined(__has_include)
#  if __has_include("ring_test_cfg.h")
#    include "ring_test_cfg.h"
#  endif
#endif
#ifndef RING_TEST_ID
#define RING_TEST_ID 1
#endif

// Every tests/testNN_*.c defines its three hooks as testNN_init/process/on_bt_event.
// app.c links all of them and dispatches to the one selected by RING_TEST_ID.
#define RING_TEST_HOOKS(NN) \
  void test##NN##_init(void); \
  void test##NN##_process(void); \
  void test##NN##_on_bt_event(sl_bt_msg_t *evt)

RING_TEST_HOOKS(01); RING_TEST_HOOKS(02); RING_TEST_HOOKS(03); RING_TEST_HOOKS(04);
RING_TEST_HOOKS(05); RING_TEST_HOOKS(06); RING_TEST_HOOKS(07); RING_TEST_HOOKS(08);

// Start-of-RTT banner for every test: first line the RTT stream shows after
// reset. Uses the same TEST label as the FLASH NOW banner printed by
// scripts/build-flash.ps1, so bench and log agree on which test is running.
#define RING_TEST_BANNER(label) \
  RING_LOG("\r\n==================== pilOt RING TEST START ===================\r\n" \
           "[ring] " label "\r\n" \
           "==============================================================\r\n")
