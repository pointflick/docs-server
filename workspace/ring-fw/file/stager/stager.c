// pilOt OTA stager — tiny first-stage installer at 0x08000000 (16 KB).
// Runs at every reset, before the application:
//   1. If the meta page (0x08004000) holds a valid PENDING record, verify
//      the staged image CRC in the staging slot, erase the app slot, copy
//      staging -> app, verify again, then erase the meta page. A power
//      loss anywhere before the meta erase leaves PENDING set, so the next
//      boot simply reinstalls from the intact staging slot.
//   2. Jump to the application at RING_OTA_APP_ADDR (VTOR/MSP from its
//      vector table). If there is no valid app and no pending install,
//      spin forever — SWD is the recovery path (flash stager + app again).
// Layout constants must match app/ring_logic.h (RING_OTA_*) and the app
// linker patch in scripts/build-flash.ps1. Built by scripts/build-stager.ps1
// from SDK startup + em_msc/em_cmu; no clock-tree programming (reset-default
// HFRCO is fine for MSC ops). Flash routines are RAM functions (em_msc).
#include <stdint.h>
#include <string.h>
#include "em_device.h"
#include "em_msc.h"
#include "core_cm33.h"

#define META_ADDR   0x08004000u
#define APP_ADDR    0x08006000u
#define STAGE_ADDR  0x0805C000u
#define SLOT_SIZE   0x00056000u
#define PAGE_SIZE   0x00002000u
#define META_MAGIC  0x41544F52u   // 'ROTA'
#define META_PENDING 2u

typedef struct {
  uint32_t magic, state, size, crc, meta_crc;
} meta_t;                           // 20 bytes; matches ring_ble.c

static uint32_t crc_update(uint32_t crc, const uint8_t *p, uint32_t n)
{
  for (uint32_t i = 0; i < n; i++) {
    crc ^= p[i];
    for (int b = 0; b < 8; b++) {
      crc = (crc >> 1) ^ (0xEDB88320u & (uint32_t)-(int32_t)(crc & 1u));
    }
  }
  return crc;
}

static uint32_t flash_crc32(uint32_t addr, uint32_t n)
{
  uint32_t crc = 0xFFFFFFFFu;
  const uint8_t *p = (const uint8_t *)addr;
  crc = crc_update(crc, p, n);
  return crc ^ 0xFFFFFFFFu;
}

__attribute__((noreturn)) static void hang(void)
{
  for (;;) { }
}

__attribute__((noreturn)) static void jump_to_app(void)
{
  uint32_t sp = *(volatile uint32_t *)APP_ADDR;
  uint32_t pc = *(volatile uint32_t *)(APP_ADDR + 4u);
  // SDK apps place the initial SP after .bss (~0x20000ac0), not at RAM top:
  // accept any 8-aligned SP inside SRAM.
  if (sp < 0x20000400u || sp > 0x20010000u || (sp & 7u) != 0
      || pc < APP_ADDR || pc >= APP_ADDR + SLOT_SIZE || (pc & 1u) == 0) {
    hang();
  }
  __disable_irq();
  __set_MSPLIM(0);            // app sets its own limit; ours would fault its first push
  SCB->VTOR = APP_ADDR;
  __set_MSP(sp);
  __DSB();
  __ISB();
  __enable_irq();             // reset state is PRIMASK=0; the app never re-enables IRQs itself (radio would stay silent)
  ((void (*)(void))(pc))();
  hang();
}

// newlib nano stubs (no stdio/syscalls in the stager)
void _exit(int status)
{
  (void)status;
  hang();
}

// Entry reached from __cmsis_start (Reset_Handler_C already copied RAM
// functions and ran the copy/zero tables). We deliberately do NOT use
// newlib crt0 (_mainCRTStartup): its SP/init_array machinery needs the
// full SDK linker symbol layout. main() never returns here.
__attribute__((noreturn)) void _start(void)
{
  extern int main(void);
  (void)main();
  hang();
}

int main(void)
{
  const volatile meta_t *meta = (const volatile meta_t *)META_ADDR;
  uint32_t magic = meta->magic, state = meta->state;
  uint32_t size = meta->size, crc = meta->crc;
  uint32_t meta_crc = crc_update(0xFFFFFFFFu, (const uint8_t *)meta, 16u) ^ 0xFFFFFFFFu;

  if (magic == META_MAGIC && state == META_PENDING
      && size > 0u && size <= SLOT_SIZE
      && meta_crc == meta->meta_crc
      && flash_crc32(STAGE_ADDR, size) == crc) {
    MSC_Init();
    uint32_t pages = (size + PAGE_SIZE - 1u) / PAGE_SIZE;
    // Erase only the app slot now; the meta page is erased post-verify (below),
    // so a power loss mid-install leaves PENDING set and the next boot retries.
    for (uint32_t pg = 0; pg < pages; pg++) {
      if (MSC_ErasePage((uint32_t *)(APP_ADDR + pg * PAGE_SIZE)) != 0) { hang(); }
    }
    static uint8_t buf[256];
    for (uint32_t off = 0; off < size; off += sizeof(buf)) {
      uint32_t remain = size - off;
      uint32_t chunk = remain > sizeof(buf) ? sizeof(buf) : remain;
      uint32_t prog = (chunk + 3u) & ~3u;
      memset(buf, 0xFF, sizeof(buf));
      memcpy(buf, (const void *)(STAGE_ADDR + off), chunk);
      if (MSC_WriteWord((uint32_t *)(APP_ADDR + off), buf, prog) != 0) { hang(); }
    }
    if (flash_crc32(APP_ADDR, size) != crc) { hang(); }   // keep PENDING: retry next boot
    // Clear PENDING only after the copy verified. Verify the erase and retry
    // a few times; if it still will not clear, the next boot simply reinstalls
    // from the intact staging slot (slower, never bricked).
    for (int tries = 0; tries < 3; tries++) {
      (void)MSC_ErasePage((uint32_t *)META_ADDR);
      if (*(const volatile uint32_t *)META_ADDR == 0xFFFFFFFFu) { break; }
    }
    MSC_Deinit();
  }
  jump_to_app();
  return 0;   // unreachable
}
