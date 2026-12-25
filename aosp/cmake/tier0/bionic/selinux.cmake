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
# libselinux, libpcre2 and libpackagelistparser, as Android builds them,
# and a test of the project.  libselinux has the patches of
# aosp/patches/selinux: its FreeBSD backend (src/freebsd.c) uses
# mac_sebsd(4) in place of selinuxfs and /proc/<pid>/attr.
#
# The flags are those of the Android.bp files, after Soong's global flags;
# libselinux needs the global -DANDROID for its Android code.

set(SELINUX "${AOSP_EXTERNAL}/selinux/libselinux")
set(PCRE "${AOSP_EXTERNAL}/pcre")
if(NOT EXISTS "${SELINUX}/src/android/android_device.c" OR
    NOT EXISTS "${PCRE}/src/pcre2_compile.c")
	message(FATAL_ERROR "libselinux or pcre is missing; run aosp/fetch.sh "
	    "--project platform/external/selinux:libselinux "
	    "--project platform/external/pcre")
endif()

# libpcre2.so: pcre_defaults and libpcre2 of external/pcre/Android.bp.
# Its src/config.h has no SUPPORT_JIT, so it makes no executable memory.
set(PCRE2_SRCS auto_possess chartables chkdint compile compile_class config
    context convert dfa_match error extuni find_bracket jit_compile
    maketables match_data match newline ord2utf pattern_info script_run
    serialize string_utils study substitute substring tables ucd valid_utf
    xclass)
list(TRANSFORM PCRE2_SRCS PREPEND "${PCRE}/src/pcre2_")
list(TRANSFORM PCRE2_SRCS APPEND ".c")
system_library(pcre2_shared SONAME libpcre2.so SRCS ${PCRE2_SRCS}
    SOONG EXTERNAL)
set_target_properties(pcre2_shared PROPERTIES OUTPUT_NAME libpcre2)
target_include_directories(pcre2_shared PRIVATE "${PCRE}/include")
set(PCRE2_CFLAGS -DHAVE_CONFIG_H -Wall -Werror -DPCRE2_CODE_UNIT_WIDTH=8)
target_compile_options(pcre2_shared PRIVATE
    "$<$<COMPILE_LANGUAGE:C,CXX>:${PCRE2_CFLAGS}>")

# libpackagelistparser.so of system/core/libpackagelistparser.  logd keeps
# its static library (logd.cmake).  libc++ is static in it and its symbols
# stay local, as in the other system libraries of tier 0.
system_library(packagelistparser_shared SONAME libpackagelistparser.so
    SRCS "${PKGLIST}/packagelistparser.cpp" LIBS log_shared ${LIBCXX_STATIC})
set_target_properties(packagelistparser_shared PROPERTIES
    OUTPUT_NAME libpackagelistparser)
soong_system_includes(packagelistparser_shared "${CXX_INCLUDE}")
target_include_directories(packagelistparser_shared PRIVATE
    "${PKGLIST}/include" ${SYSTEM_INCLUDES})
target_link_options(packagelistparser_shared PRIVATE
    -Wl,--exclude-libs,ALL)

# libselinux.so: libselinux_defaults and the android target of
# libselinux/Android.bp, with its version script exported.map.txt.  The
# flags start with the one of libselinux_flags_defaults:
# RELEASE_SELINUX_DATA_DATA_IGNORE is true in the release.
set(SELINUX_SRCS android/android.c android/android_seapp.c avc.c
    avc_internal.c avc_sidtab.c booleans.c callbacks.c canonicalize_context.c
    checkAccess.c check_context.c compute_av.c compute_create.c
    compute_member.c context.c deny_unknown.c disable.c enabled.c
    fgetfilecon.c freebsd.c freecon.c fsetfilecon.c get_initial_context.c
    getenforce.c getfilecon.c getpeercon.c hashtab.c init.c label.c
    label_backends_android.c label_file.c label_support.c lgetfilecon.c
    load_policy.c lsetfilecon.c mapping.c matchpathcon.c policyvers.c
    procattr.c regex.c reject_unknown.c selinux_internal.c sestatus.c
    setenforce.c setfilecon.c setrans_client.c sha1.c stringrep.c
    android/android_device.c)
list(TRANSFORM SELINUX_SRCS PREPEND "${SELINUX}/src/")
set(SELINUX_INCLUDES "${SELINUX}/include" "${SELINUX}/src" "${PCRE}/include"
    "${PKGLIST}/include" "${LIBBASE}/include"
    "${AOSP_SYSTEM}/core/libcutils/include" "${LIBLOG}/include")
set(SELINUX_CFLAGS -DSELINUX_FLAGS_DATA_DATA_IGNORE
    -DNO_PERSISTENTLY_STORED_PATTERNS -DDISABLE_SETRANS -DDISABLE_BOOL
    -D_GNU_SOURCE -DNO_MEDIA_BACKEND -DNO_X_BACKEND -DNO_DB_BACKEND -Wall
    -Werror -Wno-error=missing-noreturn -Wno-error=unused-function
    -Wno-error=unused-variable -DUSE_PCRE2 -DAUDITD_LOG_TAG=1003
    -DHAVE_STRLCPY -DHAVE_REALLOCARRAY)
system_library(selinux_shared SONAME libselinux.so
    MAP "${SELINUX}/exported.map.txt" SRCS ${SELINUX_SRCS}
    LIBS pcre2_shared log_shared packagelistparser_shared
    SOONG EXTERNAL)
set_target_properties(selinux_shared PROPERTIES OUTPUT_NAME libselinux)
target_include_directories(selinux_shared PRIVATE ${SELINUX_INCLUDES})
target_compile_options(selinux_shared PRIVATE
    "$<$<COMPILE_LANGUAGE:C,CXX>:${SELINUX_CFLAGS}>")

# libselinux.a, the static variant of the same cc_library.  The test calls
# functions that exported.map.txt keeps out of libselinux.so.
add_library(selinux_static STATIC ${SELINUX_SRCS})
soong_cc(selinux_static EXTERNAL)
target_include_directories(selinux_static PRIVATE ${SELINUX_INCLUDES})
target_compile_options(selinux_static PRIVATE
    "$<$<COMPILE_LANGUAGE:C,CXX>:${SELINUX_CFLAGS}>")

# libselinux_freebsd_test: libselinux on mac_sebsd(4)
# (docs/specs/libselinux-freebsd-backend.md, section 6.2), with a small
# file_contexts file and two compiled policies next to the program: Android's
# policy and a policy that allows unknown classes.  They are test data of
# Fuchsia Starnix (BSD-3-Clause), which the tests of mac_sebsd(4) also use;
# aosp_sepolicy is Starnix's copy of AOSP's policy.  The tests run as root
# and one at a time, because they load policies and set the enforcing mode,
# and then once outside the jail.
set(SEBSD_TESTDATA "/home/dev/sebsd/testdata" CACHE PATH
    "Starnix's SELinux test data (src/starnix/lib/selinux/testdata)")
system_test(libselinux_freebsd_test
    SRCS "${CMAKE_CURRENT_SOURCE_DIR}/libselinux_freebsd_test.cpp"
    LIBS gtest_main selinux_static pcre2_shared packagelistparser_shared
    INCLUDES "${SELINUX}/include")
add_test(NAME libselinux_freebsd_test COMMAND ${RUN_SUITE}
    -j "${GEN}/bionic-tests-jail.conf" -r -s
    -d "${CMAKE_CURRENT_SOURCE_DIR}/libselinux_freebsd_test.file_contexts"
    -d "${SEBSD_TESTDATA}/policies/aosp_sepolicy"
    -d "${SEBSD_TESTDATA}/composite_policies/compiled/handle_unknown_policy-allow"
    "${CMAKE_CURRENT_SOURCE_DIR}/libselinux_freebsd_test.excluded"
    "$<TARGET_FILE:linker64>" "$<TARGET_FILE:libselinux_freebsd_test>")
set_tests_properties(libselinux_freebsd_test PROPERTIES
    ENVIRONMENT "LD_LIBRARY_PATH=${GEN};${RUN_SUITE_PATH}"
    FIXTURES_SETUP sebsd_policy)
add_test(NAME libselinux_freebsd_host_test COMMAND ${RUN_SUITE} -s
    "${CMAKE_CURRENT_SOURCE_DIR}/libselinux_freebsd_test.excluded"
    "$<TARGET_FILE:linker64>" "$<TARGET_FILE:libselinux_freebsd_test>")
set_tests_properties(libselinux_freebsd_host_test PROPERTIES
    ENVIRONMENT "LD_LIBRARY_PATH=${GEN};${RUN_SUITE_PATH}")
# The selinux_mapping tests of bionic need Android's policy, which
# libselinux_freebsd_test loads.  As a fixture, libselinux_freebsd_test also
# runs when ctest -R selects only a bionic suite, and the bionic suites do
# not run when it fails.
set_tests_properties(bionic_unit_tests bionic_unit_tests_static PROPERTIES
    FIXTURES_REQUIRED sebsd_policy)

# selinux_android_setcontext() reads the seapp_contexts files of the Android
# root.  /system/etc/selinux/plat_seapp_contexts is the small file of
# libselinux_freebsd_test.
add_custom_target(android_root_selinux ALL
    COMMAND "${CMAKE_COMMAND}" -E make_directory "${ROOT}/system/etc/selinux"
    COMMAND "${CMAKE_COMMAND}" -E copy
        "${CMAKE_CURRENT_SOURCE_DIR}/libselinux_freebsd_test.seapp_contexts"
        "${ROOT}/system/etc/selinux/plat_seapp_contexts"
    DEPENDS "${CMAKE_CURRENT_SOURCE_DIR}/libselinux_freebsd_test.seapp_contexts"
    VERBATIM)
add_dependencies(android_root_selinux android_root_platform)
