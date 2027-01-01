// Studio graft point: replaces the generated app.c in the ring_hw_tests project.
// Generated main.c calls app_init after sl_system_init / Bluetooth stack init,
// app_process_action in the main loop, and sl_bt_on_event for stack events.
// Build with exactly one test: -DRING_TEST_ID=<1..8> (README "Tests").
#include "ring_board.h"
#include "ring_tests.h"
#include "sl_bt_api.h"

// Link in exactly one test translation unit (see tests/). Declared per-ID so a
// missing file fails at link time naming the test, not silently at runtime.
#if RING_TEST_ID == 1
extern void test01_init(void); extern void test01_process(void); extern void test01_on_bt_event(sl_bt_msg_t*);
static void (*const s_init)(void) = test01_init;
static void (*const s_process)(void) = test01_process;
static void (*const s_bt)(sl_bt_msg_t*) = test01_on_bt_event;
#elif RING_TEST_ID == 2
extern void test02_init(void); extern void test02_process(void); extern void test02_on_bt_event(sl_bt_msg_t*);
static void (*const s_init)(void) = test02_init;
static void (*const s_process)(void) = test02_process;
static void (*const s_bt)(sl_bt_msg_t*) = test02_on_bt_event;
#elif RING_TEST_ID == 3
extern void test03_init(void); extern void test03_process(void); extern void test03_on_bt_event(sl_bt_msg_t*);
static void (*const s_init)(void) = test03_init;
static void (*const s_process)(void) = test03_process;
static void (*const s_bt)(sl_bt_msg_t*) = test03_on_bt_event;
#elif RING_TEST_ID == 4
extern void test04_init(void); extern void test04_process(void); extern void test04_on_bt_event(sl_bt_msg_t*);
static void (*const s_init)(void) = test04_init;
static void (*const s_process)(void) = test04_process;
static void (*const s_bt)(sl_bt_msg_t*) = test04_on_bt_event;
#elif RING_TEST_ID == 5
extern void test05_init(void); extern void test05_process(void); extern void test05_on_bt_event(sl_bt_msg_t*);
static void (*const s_init)(void) = test05_init;
static void (*const s_process)(void) = test05_process;
static void (*const s_bt)(sl_bt_msg_t*) = test05_on_bt_event;
#elif RING_TEST_ID == 6
extern void test06_init(void); extern void test06_process(void); extern void test06_on_bt_event(sl_bt_msg_t*);
static void (*const s_init)(void) = test06_init;
static void (*const s_process)(void) = test06_process;
static void (*const s_bt)(sl_bt_msg_t*) = test06_on_bt_event;
#elif RING_TEST_ID == 7
extern void test07_init(void); extern void test07_process(void); extern void test07_on_bt_event(sl_bt_msg_t*);
static void (*const s_init)(void) = test07_init;
static void (*const s_process)(void) = test07_process;
static void (*const s_bt)(sl_bt_msg_t*) = test07_on_bt_event;
#elif RING_TEST_ID == 8
extern void test08_init(void); extern void test08_process(void); extern void test08_on_bt_event(sl_bt_msg_t*);
static void (*const s_init)(void) = test08_init;
static void (*const s_process)(void) = test08_process;
static void (*const s_bt)(sl_bt_msg_t*) = test08_on_bt_event;
#else
#error "RING_TEST_ID must be 1..8 (set it in the build configuration)"
#endif

// All tests/*.c are compiled in; this table calls only the selected test.
// Unused tests cost flash but never run (test-grade trade-off, keeps the
// Studio build to a single -DRING_TEST_ID change per test).

void app_init(void)
{
  board_init();
  board_stage(RING_STAGE_BOOT);   // purple blink until the test signals its own stage
  RING_LOG("[ring] boot test=%d\r\n", RING_TEST_ID);
  s_init();
}

void app_process_action(void)
{
  board_rgb_tick();   // keep RGB PWM alive whatever the test is doing
  s_process();
}

void sl_bt_on_event(sl_bt_msg_t *evt)
{
  // Boot event: stack is up; tests start advertising/pairing from here.
  if (SL_BT_MSG_ID(evt->header) == sl_bt_evt_system_boot_id) {
    RING_LOG("[ble] system_boot (flash=%lu)\r\n",
             (unsigned long)evt->data.evt_system_boot.major);
  }
  s_bt(evt);
}
