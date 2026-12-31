/*
 * Copyright (c) 2026 Ayeed Shaikh <Ayeed.AI10@race.reva.edu.in>
 *
 * SPDX-License-Identifier: BSD-2-Clause
 *
 * Redistribution and use in source and binary forms, with or without
 * modification, are permitted provided that the following conditions
 * are met:
 * 1. Redistributions of source code must retain the above copyright
 *    notice, this list of conditions and the following disclaimer.
 * 2. Redistributions in binary form must reproduce the above copyright
 *    notice, this list of conditions and the following disclaimer in the
 *    documentation and/or other materials provided with the distribution.
 *
 * THIS SOFTWARE IS PROVIDED BY THE AUTHOR AND CONTRIBUTORS ``AS IS'' AND
 * ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT LIMITED TO, THE
 * IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR A PARTICULAR PURPOSE
 * ARE DISCLAIMED.  IN NO EVENT SHALL THE AUTHOR OR CONTRIBUTORS BE LIABLE
 * FOR ANY DIRECT, INDIRECT, INCIDENTAL, SPECIAL, EXEMPLARY, OR CONSEQUENTIAL
 * DAMAGES (INCLUDING, BUT NOT LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS
 * OR SERVICES; LOSS OF USE, DATA, OR PROFITS; OR BUSINESS INTERRUPTION)
 * HOWEVER CAUSED AND ON ANY THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT
 * LIABILITY, OR TORT (INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY
 * OUT OF THE USE OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF
 * SUCH DAMAGE.
 */

// android_set_ioprio() and android_get_ioprio() of libcutils in the
// bionic_tests jail.  libcutils calls ioprio_set(2) and ioprio_get(2) with
// syscall(2), and the freebsd-src fork has both calls with the Linux
// values.  A process can lower its own I/O priority without privilege.

#include <unistd.h>

#include <cutils/iosched_policy.h>
#include <gtest/gtest.h>

TEST(libcutils_freebsd, ioprio_best_effort) {
  IoSchedClass clazz;
  int ioprio;
  ASSERT_EQ(0, android_set_ioprio(getpid(), IoSchedClass_BE, 7));
  ASSERT_EQ(0, android_get_ioprio(getpid(), &clazz, &ioprio));
  EXPECT_EQ(IoSchedClass_BE, clazz);
  EXPECT_EQ(7, ioprio);
}

TEST(libcutils_freebsd, ioprio_idle) {
  IoSchedClass clazz;
  int ioprio;
  ASSERT_EQ(0, android_set_ioprio(getpid(), IoSchedClass_IDLE, 0));
  ASSERT_EQ(0, android_get_ioprio(getpid(), &clazz, &ioprio));
  EXPECT_EQ(IoSchedClass_IDLE, clazz);
  EXPECT_EQ(0, ioprio);
}
