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
# external/llvm-libc: the arm64 modules of its Android.bp.  llvmlibc goes
# into libc.a, libc.so and the C library of linker64 with libc_common,
# which has it in its whole_static_libs (libc/Android.bp).
# llvmlibc_tests runs in the bionic_tests jail with the test framework of
# llvm-libc, not googletest (gtest: false):
#
#   ctest --test-dir <build> -R llvmlibc_tests -V
#
# The test framework needs src/__support/OSUtil/freebsd/io.h, which
# aosp/patches/llvm-libc adds.

set(LLVM_LIBC_SRC "${AOSP_EXTERNAL}/llvm-libc" CACHE PATH
    "external/llvm-libc checkout with the patches of aosp/patches/llvm-libc")
if(NOT EXISTS "${LLVM_LIBC_SRC}/src/stdlib/qsort.cpp")
	message(FATAL_ERROR "${LLVM_LIBC_SRC} is missing; run aosp/fetch.sh "
	    "--project platform/external/llvm-libc")
endif()

# llvmlibc_defaults, and the cppflags of llvmlibc.
set(LLVMLIBC_CPPFLAGS -DLIBC_NAMESPACE=llvmlibc -DLIBC_COPT_PUBLIC_PACKAGING
    -DLIBC_ERRNO_MODE=LIBC_ERRNO_MODE_SYSTEM_INLINE)
set(LLVMLIBC_SRCS __support/CPP/new.cpp search/hcreate.cpp
    search/hcreate_r.cpp search/hdestroy.cpp search/hdestroy_r.cpp
    search/hsearch/global.cpp search/hsearch.cpp search/hsearch_r.cpp
    search/insque.cpp search/lfind.cpp search/lsearch.cpp search/remque.cpp
    stdlib/bsearch.cpp stdlib/qsort.cpp stdlib/qsort_r.cpp wchar/wcpcpy.cpp
    wchar/wcpncpy.cpp wchar/wcscat.cpp wchar/wcschr.cpp wchar/wcscmp.cpp
    wchar/wcscpy.cpp wchar/wcscspn.cpp wchar/wcslcat.cpp wchar/wcslcpy.cpp
    wchar/wcsncat.cpp wchar/wcsncmp.cpp wchar/wcsncpy.cpp wchar/wcsnlen.cpp
    wchar/wcspbrk.cpp wchar/wcsrchr.cpp wchar/wcsspn.cpp wchar/wcsstr.cpp
    wchar/wcstok.cpp wchar/wmemcmp.cpp)
list(TRANSFORM LLVMLIBC_SRCS PREPEND "${LLVM_LIBC_SRC}/src/")
add_library(llvmlibc OBJECT ${LLVMLIBC_SRCS})
soong_cc(llvmlibc EXTERNAL)
target_include_directories(llvmlibc PRIVATE "${LLVM_LIBC_SRC}")
target_compile_options(llvmlibc PRIVATE ${LLVMLIBC_CPPFLAGS}
    "-DLLVM_LIBC_FUNCTION_ATTR=__attribute__((visibility(\"default\")))")

# The test modules need the jail and the static libc++ of tests.cmake.
if(NOT DEFINED RUN_SUITE)
	return()
endif()

# llvmlibc_test_harness, a cc_test_library with the gtest default: its
# gtest flags, and libgtest_main and libgtest, which add no object to
# llvmlibc_tests.
set(LLVMLIBC_HARNESS_SRCS src/__support/StringUtil/error_to_string.cpp
    test/UnitTest/LibcTest.cpp test/UnitTest/TestLogger.cpp
    test/UnitTest/LibcTestMain.cpp)
list(TRANSFORM LLVMLIBC_HARNESS_SRCS PREPEND "${LLVM_LIBC_SRC}/")
add_library(llvmlibc_test_harness STATIC ${LLVMLIBC_HARNESS_SRCS})
soong_cc(llvmlibc_test_harness EXTERNAL TEST GTEST)
soong_system_includes(llvmlibc_test_harness "${CXX_INCLUDE}")
target_include_directories(llvmlibc_test_harness PRIVATE "${LLVM_LIBC_SRC}")
target_compile_options(llvmlibc_test_harness PRIVATE ${LLVMLIBC_CPPFLAGS})
target_link_libraries(llvmlibc_test_harness INTERFACE gtest_main gtest)

# llvmlibc_tests: the arm64 tests, with llvmlibc and the harness, libc++
# (static in tier 0) and the system shared libraries.
set(LLVMLIBC_TEST_SRCS search/hsearch_test.cpp search/insque_test.cpp
    search/lfind_test.cpp search/lsearch_test.cpp stdlib/bsearch_test.cpp
    stdlib/qsort_r_test.cpp wchar/wcpcpy_test.cpp wchar/wcpncpy_test.cpp
    wchar/wcscat_test.cpp wchar/wcschr_test.cpp wchar/wcscmp_test.cpp
    wchar/wcscpy_test.cpp wchar/wcscspn_test.cpp wchar/wcslcat_test.cpp
    wchar/wcslcpy_test.cpp wchar/wcsncat_test.cpp wchar/wcsncmp_test.cpp
    wchar/wcsncpy_test.cpp wchar/wcsnlen_test.cpp wchar/wcspbrk_test.cpp
    wchar/wcsrchr_test.cpp wchar/wcsspn_test.cpp wchar/wcsstr_test.cpp
    wchar/wcstok_test.cpp wchar/wmemcmp_test.cpp)
list(TRANSFORM LLVMLIBC_TEST_SRCS PREPEND "${LLVM_LIBC_SRC}/test/src/")
add_executable(llvmlibc_tests ${LLVMLIBC_TEST_SRCS}
    $<TARGET_OBJECTS:llvmlibc>)
soong_cc(llvmlibc_tests EXTERNAL TEST)
add_dependencies(llvmlibc_tests crt)
soong_system_includes(llvmlibc_tests "${CXX_INCLUDE}")
target_include_directories(llvmlibc_tests PRIVATE "${LLVM_LIBC_SRC}")
target_compile_options(llvmlibc_tests PRIVATE ${LLVMLIBC_CPPFLAGS})
target_link_options(llvmlibc_tests PRIVATE "${GEN}/crtbegin_dynamic.o")
target_link_libraries(llvmlibc_tests PRIVATE llvmlibc_test_harness
    ${LIBCXX_STATIC} c_shared m_shared dl_shared "${GEN}/crtend.o")
set_target_properties(llvmlibc_tests PROPERTIES SKIP_BUILD_RPATH ON
    LINK_DEPENDS "${GEN}/crtbegin_dynamic.o")
if(BUILTINS_LIB)
	target_link_libraries(llvmlibc_tests PRIVATE "${BUILTINS_LIB}")
endif()
# Android runs the suite in one process, so its tests run one at a time.
add_test(NAME llvmlibc_tests COMMAND ${RUN_SUITE}
    -j "${GEN}/bionic-tests-jail.conf" -l -s
    "${CMAKE_CURRENT_SOURCE_DIR}/llvmlibc_tests.excluded"
    "$<TARGET_FILE:linker64>" "$<TARGET_FILE:llvmlibc_tests>")
set_tests_properties(llvmlibc_tests PROPERTIES
    ENVIRONMENT "LD_LIBRARY_PATH=${GEN};${RUN_SUITE_PATH}")
