# Copyright (c) 2026 Ayeed Shaikh <Ayeed.AI10@race.reva.edu.in>
#
# SPDX-License-Identifier: BSD-2-Clause
#
# Redistribution and use in source and binary forms, with or without
# modification, are permitted provided that the following conditions
# are met:
# 1. Redistributions of source code must retain the above copyright
#    notice, this list of conditions and the following disclaimer.
# 2. Redistributions in binary form must reproduce the above copyright
#    notice, this list of conditions and the following disclaimer in the
#    documentation and/or other materials provided with the distribution.
#
# THIS SOFTWARE IS PROVIDED BY THE AUTHOR AND CONTRIBUTORS ``AS IS'' AND
# ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT LIMITED TO, THE
# IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR A PARTICULAR PURPOSE
# ARE DISCLAIMED.  IN NO EVENT SHALL THE AUTHOR OR CONTRIBUTORS BE LIABLE
# FOR ANY DIRECT, INDIRECT, INCIDENTAL, SPECIAL, EXEMPLARY, OR CONSEQUENTIAL
# DAMAGES (INCLUDING, BUT NOT LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS
# OR SERVICES; LOSS OF USE, DATA, OR PROFITS; OR BUSINESS INTERRUPTION)
# HOWEVER CAUSED AND ON ANY THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT
# LIABILITY, OR TORT (INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY
# OUT OF THE USE OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF
# SUCH DAMAGE.
#
# Initial cache for LLVM libunwind on bionic-freebsd, as the Android
# toolchain builds it (LibUnwindBuilder of toolchain/llvm_android): LLVM's
# runtimes build at the tag of our clang, with aosp/patches/llvm-project
# applied.  Tier 0 builds two copies, each in its own build directory.
# libunwind.a has hidden symbols, for linker64 and the static programs:
#
#   cmake -G Ninja -C aosp/cmake/tier0/libunwind.cmake \
#       -S /home/dev/src/llvm-project/runtimes -B /home/dev/build/libunwind \
#       -DCMAKE_TOOLCHAIN_FILE=config/toolchain/aarch64-freebsd-android37.cmake
#   ninja -C /home/dev/build/libunwind unwind
#   cp /home/dev/build/libunwind/lib/libunwind.a \
#       /home/dev/build/sysroot-bionic-freebsd/usr/lib/libunwind.a
#
# libunwind-exported.a exports its symbols, and libc.so takes all of it.
# Give the same commands with -B /home/dev/build/libunwind-exported,
# -DLIBUNWIND_HIDE_SYMBOLS=OFF and -DLIBUNWIND_USE_FRAME_HEADER_CACHE=ON,
# and copy lib/libunwind.a to usr/lib/libunwind-exported.a.  The bionic
# headers must be in the sysroot first (cmake --install of
# aosp/cmake/tier0/bionic).

set(CMAKE_BUILD_TYPE Release CACHE STRING "")
set(CMAKE_POSITION_INDEPENDENT_CODE ON CACHE BOOL "")
set(LLVM_ENABLE_RUNTIMES libunwind CACHE STRING "")
set(LLVM_INCLUDE_TESTS OFF CACHE BOOL "")
set(LLVM_INCLUDE_DOCS OFF CACHE BOOL "")

set(LIBUNWIND_ENABLE_SHARED OFF CACHE BOOL "")
set(LIBUNWIND_ENABLE_ASSERTIONS OFF CACHE BOOL "")
set(LIBUNWIND_HIDE_SYMBOLS ON CACHE BOOL "")
set(LIBUNWIND_USE_FRAME_HEADER_CACHE OFF CACHE BOOL "")
# The cflags of LibUnwindBuilder and of AndroidAArch64Config.
set(LIBUNWIND_ADDITIONAL_COMPILE_FLAGS -D_LIBUNWIND_USE_DLADDR=0
    -ffunction-sections -fdata-sections -D__BIONIC_NO_PAGE_SIZE_MACRO
    -mbranch-protection=standard CACHE STRING "")