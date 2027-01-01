/* pilOt OTA stager linker script: 16 KB at flash base.
 * Follows the SDK app linker patterns (.ramfunc copied to RAM by startup
 * CopyFunctionsToRam, one-entry copy table for .data; GCC Zero_Table uses
 * __bss_start__/__bss_end__ directly). */
ENTRY(Reset_Handler)

MEMORY
{
  FLASH (rx)  : ORIGIN = 0x08000000, LENGTH = 0x4000
  RAM   (rwx) : ORIGIN = 0x20000000, LENGTH = 0x10000
}

__STACK_LIMIT = 0x2000F000;
__StackLimit  = 0x2000F000;
__INITIAL_SP  = 0x20010000;
__StackTop    = 0x20010000;
__stack       = 0x20010000;   /* newlib crt0 _start loads &__stack as SP */

SECTIONS
{
  .vectors :
  {
    KEEP(*(.vectors))
  } > FLASH

  .ramfunc : ALIGN(32)
  {
    . = ALIGN(32);
    __vma_ramfuncs_start__ = .;
    *(text_application_ram)
    . = ALIGN(32);
    __vma_ramfuncs_end__ = .;
  } > RAM AT > FLASH

  __lma_ramfuncs_start__ = LOADADDR(.ramfunc);
  __lma_ramfuncs_end__   = LOADADDR(.ramfunc) + SIZEOF(.ramfunc);
  __ramfuncs_start__     = __vma_ramfuncs_start__;
  __ramfuncs_end__       = __vma_ramfuncs_end__;

  .text :
  {
    *(.text*)
    *(.rodata*)
    *(.ARM.extab* .gnu.linkonce.armextab.*)
    *(.ARM.exidx* .gnu.linkonce.armexidx.*)
    *(.init) *(.fini)
    *(.ctors) *(.dtors)
    *(.eh_frame*)
  } > FLASH

  .copy.table :
  {
    . = ALIGN(4);
    __copy_table_start__ = .;
    LONG(__etext)
    LONG(__data_start__)
    LONG((__data_end__ - __data_start__) / 4)
    __copy_table_end__ = .;
  } > FLASH

  .zero.table :
  {
    . = ALIGN(4);
    __zero_table_start__ = .;
    LONG(__bss_start__)
    LONG((__bss_end__ - __bss_start__) / 4)
    __zero_table_end__ = .;
  } > FLASH

  .data :
  {
    . = ALIGN(4);
    __data_start__ = .;
    *(.data*)
    PROVIDE_HIDDEN(__preinit_array_start = .);
    KEEP(*(.preinit_array))
    PROVIDE_HIDDEN(__preinit_array_end = .);
    . = ALIGN(4);
    PROVIDE_HIDDEN(__init_array_start = .);
    KEEP(*(SORT(.init_array.*)))
    KEEP(*(.init_array))
    PROVIDE_HIDDEN(__init_array_end = .);
    PROVIDE_HIDDEN(__fini_array_start = .);
    KEEP(*(.fini_array))
    KEEP(*(.fini_array.*))
    PROVIDE_HIDDEN(__fini_array_end = .);
    . = ALIGN(4);
    __data_end__ = .;
  } > RAM AT > FLASH

  __etext = LOADADDR(.data);

  .bss :
  {
    . = ALIGN(4);
    __bss_start__ = .;
    *(.bss*)
    *(COMMON)
    . = ALIGN(4);
    __bss_end__ = .;
  } > RAM

  ASSERT(__etext <= ORIGIN(FLASH) + LENGTH(FLASH), "stager flash overflow (>16 KB)")
}
