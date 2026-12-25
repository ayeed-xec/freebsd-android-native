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

// libselinux on mac_sebsd(4).  The suite libselinux_freebsd runs in the
// bionic_tests jail (mac.sebsd = 2), as root and one test at a time: each
// test loads Android's policy in permissive mode, and one test sets the
// enforcing mode for a moment.  Each test runs in its own process, so a
// test that changes the context of its process changes no other test.
// libselinux_freebsd_host runs outside the jail, and
// libselinux_freebsd_boot before the first policy load of a boot.
//
// The expected decisions and contexts are the results of tools/sebsd
// (sebsd_query) for the same policy, Starnix's copy of AOSP's policy.

#include <errno.h>
#include <fcntl.h>
#include <limits.h>
#include <pthread.h>
#include <security/mac_sebsd/mac_sebsd.h>
#include <stdlib.h>
#include <string.h>
#include <sys/mac.h>
#include <sys/socket.h>
#include <sys/stat.h>
#include <sys/sysctl.h>
#include <sys/un.h>
#include <sys/wait.h>
#include <sys/xattr.h>
#include <unistd.h>

#include <string>
#include <thread>

#include <android-base/file.h>
#include <android-base/scopeguard.h>
#include <android-base/unique_fd.h>
#include <gtest/gtest.h>
#include <private/android_filesystem_config.h>
#include <selinux/android.h>
#include <selinux/avc.h>
#include <selinux/label.h>
#include <selinux/selinux.h>

using android::base::unique_fd;

static constexpr char kShell[] = "u:r:shell:s0";
static constexpr char kApp[] = "u:r:untrusted_app:s0:c512,c768";
static constexpr char kSu[] = "u:r:su:s0";
static constexpr char kShellData[] = "u:object_r:shell_data_file:s0";
static constexpr char kAppData[] = "u:object_r:app_data_file:s0:c512,c768";
static constexpr char kSystemFile[] = "u:object_r:system_file:s0";

static int Sysctl(const char* name) {
  int value = -1;
  size_t len = sizeof(value);
  sysctlbyname(name, &value, &len, nullptr, 0);
  return value;
}

// prefix and 200 categories c0, c2, ... c398: a context of more than 900
// bytes, which no run of categories makes shorter.
static std::string LongContext(const char* prefix) {
  std::string con = prefix;
  for (int c = 0; c < 400; c += 2) {
    con += (c == 0 ? ":c" : ",c") + std::to_string(c);
  }
  return con;
}

static std::string SocketLabel(int fd) {
  char buf[sizeof(SEBSD_POLICY_NAME "/") + SEBSD_CONTEXT_MAX] = SEBSD_POLICY_NAME;
  struct mac label = {sizeof(buf), buf};
  socklen_t len = sizeof(label);
  if (getsockopt(fd, SOL_SOCKET, SO_LABEL, &label, &len) != 0) return "";
  return buf;
}

// Before the first load, each command of the security server gives ENOENT,
// as libselinux gets on Linux with no selinuxfs.  A policy cannot unload,
// so this test passes only in a boot with no load before it.
TEST(libselinux_freebsd_boot, before_policy_load) {
  if (is_selinux_enabled() != 1) GTEST_SKIP() << "runs in a jail with mac.sebsd";
  if (Sysctl("security.mac.sebsd.loaded") != 0) GTEST_SKIP() << "a policy is loaded";
  struct av_decision avd;
  errno = 0;
  EXPECT_EQ(-1, security_compute_av(kShell, kShellData, 1, 1, &avd));
  EXPECT_EQ(ENOENT, errno);
  errno = 0;
  EXPECT_EQ(-1, security_check_context(kShell));
  EXPECT_EQ(ENOENT, errno);
}

// Outside the jail the process is not in the scope of mac_sebsd(4), but
// the kernel gives the label of a file to each credential.
TEST(libselinux_freebsd_host, outside_the_scope) {
  if (is_selinux_enabled() != 0) GTEST_SKIP() << "runs outside the jail";
  if (Sysctl("security.mac.sebsd.loaded") != 1) GTEST_SKIP() << "no policy is loaded";
  TemporaryFile tf;
  char* con = nullptr;
  ASSERT_GT(getfilecon(tf.path, &con), 0) << strerror(errno);
  EXPECT_NE(nullptr, strchr(con, ':'));
  EXPECT_EQ(nullptr, strchr(con, '+'));
  freecon(con);
}

class libselinux_freebsd : public testing::Test {
 protected:
  void SetUp() override {
    if (is_selinux_enabled() != 1) GTEST_SKIP() << "runs in a jail with mac.sebsd";
    ASSERT_NO_FATAL_FAILURE(ReadPolicy(&policy_));
    ASSERT_EQ(0, security_load_policy(policy_.data(), policy_.size())) << strerror(errno);
    ASSERT_EQ(0, security_setenforce(0)) << strerror(errno);
  }

  static void ReadPolicy(std::string* policy) {
    std::string path = android::base::GetExecutableDirectory() + "/aosp_sepolicy";
    ASSERT_TRUE(android::base::ReadFileToString(path, policy)) << path;
  }

  std::string policy_;
};

TEST_F(libselinux_freebsd, is_selinux_enabled) {
  EXPECT_EQ(1, is_selinux_enabled());
}

TEST_F(libselinux_freebsd, setenforce_and_status_page) {
  // su is a permissive domain of Android's policy: in enforcing mode it can
  // still go back to permissive mode.
  ASSERT_EQ(0, setcon(kSu));
  ASSERT_EQ(0, selinux_status_open(0));
  selinux_status_updated();
  {
    auto permissive = android::base::make_scope_guard([] { security_setenforce(0); });
    ASSERT_EQ(0, security_setenforce(1)) << strerror(errno);
    EXPECT_EQ(1, security_getenforce());
    EXPECT_EQ(1, selinux_status_updated());
    EXPECT_EQ(1, selinux_status_getenforce());
    errno = 0;
    EXPECT_EQ(-1, selinux_check_access(kApp, kSystemFile, "file", "write", nullptr));
    EXPECT_EQ(EACCES, errno);
    EXPECT_EQ(0, selinux_check_access(kApp, kSystemFile, "file", "read", nullptr));
  }
  EXPECT_EQ(0, security_getenforce());
  EXPECT_EQ(1, selinux_status_updated());
  EXPECT_EQ(0, selinux_status_getenforce());
}

TEST_F(libselinux_freebsd, security_policyvers) {
  EXPECT_EQ(33, security_policyvers());
}

TEST_F(libselinux_freebsd, getcon_getpidcon_getprevcon) {
  char* con = nullptr;
  ASSERT_EQ(0, getprevcon(&con));
  EXPECT_EQ(0, security_check_context(con)) << con;
  freecon(con);

  ASSERT_EQ(0, setcon(kApp));
  ASSERT_EQ(0, getcon(&con));
  EXPECT_STREQ(kApp, con);
  freecon(con);
  ASSERT_EQ(0, getpidcon(getpid(), &con));
  EXPECT_STREQ(kApp, con);
  freecon(con);

  errno = 0;
  EXPECT_EQ(-1, getpidcon(INT_MAX, &con));
  EXPECT_EQ(ENOENT, errno);
}

// On FreeBSD setcon() changes the context of each thread of the process.
TEST_F(libselinux_freebsd, setcon_applies_to_the_process) {
  pthread_barrier_t set;
  ASSERT_EQ(0, pthread_barrier_init(&set, nullptr, 2));
  std::string other;
  std::thread thread([&set, &other] {
    pthread_barrier_wait(&set);
    char* con;
    if (getcon(&con) == 0) {
      other = con;
      freecon(con);
    }
  });
  EXPECT_EQ(0, setcon(kShell));
  pthread_barrier_wait(&set);
  thread.join();
  pthread_barrier_destroy(&set);
  EXPECT_EQ(kShell, other);
  EXPECT_EQ(1, issetugid());

  // The kernel reads '+' as ',', so libselinux refuses it.
  errno = 0;
  EXPECT_EQ(-1, setcon("u:r:untrusted_app:s0:c512+c768"));
  EXPECT_EQ(EINVAL, errno);
}

// The zygote path: selinux_android_setcontext() takes the domain and the
// categories of an application from /system/etc/selinux/plat_seapp_contexts
// (libselinux_freebsd_test.seapp_contexts).  Application 12 of user 0 gets
// c12 and c256 from its application ID, and c512 and c768 from its user.
TEST_F(libselinux_freebsd, selinux_android_setcontext) {
  ASSERT_EQ(0, selinux_android_setcontext(AID_APP_START + 12, false, "default",
                                          "com.example.test"))
      << strerror(errno);
  char* con = nullptr;
  ASSERT_EQ(0, getcon(&con));
  EXPECT_STREQ("u:r:untrusted_app:s0:c12,c256,c512,c768", con);
  freecon(con);
}

// The child of setexeccon: it runs in the context of its exec, and its own
// exec attribute is clear.
TEST(libselinux_freebsd_child, DISABLED_exec) {
  char* con = nullptr;
  ASSERT_EQ(0, getcon(&con));
  EXPECT_STREQ(kShell, con);
  freecon(con);
  con = const_cast<char*>(kShell);
  ASSERT_EQ(0, getexeccon(&con));
  EXPECT_EQ(nullptr, con);
}

TEST_F(libselinux_freebsd, setexeccon) {
  ASSERT_EQ(0, setexeccon(kShell));
  std::string self = android::base::GetExecutablePath();
  pid_t pid = fork();
  ASSERT_NE(-1, pid);
  if (pid == 0) {
    execl(self.c_str(), self.c_str(), "--gtest_also_run_disabled_tests",
          "--gtest_filter=libselinux_freebsd_child.DISABLED_exec", nullptr);
    _exit(127);
  }
  int status;
  ASSERT_EQ(pid, TEMP_FAILURE_RETRY(waitpid(pid, &status, 0)));
  ASSERT_TRUE(WIFEXITED(status));
  EXPECT_EQ(0, WEXITSTATUS(status));

  char* con = nullptr;
  ASSERT_EQ(0, getexeccon(&con));
  EXPECT_STREQ(kShell, con);
  freecon(con);
  ASSERT_EQ(0, setexeccon(nullptr));
  con = const_cast<char*>(kShell);
  ASSERT_EQ(0, getexeccon(&con));
  EXPECT_EQ(nullptr, con);
}

// /tmp is a multilabel tmpfs, so each file has its own label.
TEST_F(libselinux_freebsd, setfscreatecon_per_thread) {
  TemporaryDir dir;
  pthread_barrier_t set;
  ASSERT_EQ(0, pthread_barrier_init(&set, nullptr, 2));
  auto create = [&dir, &set](const char* con, const char* name, std::string* got) {
    EXPECT_EQ(0, setfscreatecon(con));
    pthread_barrier_wait(&set);
    std::string path = std::string(dir.path) + "/" + name;
    unique_fd fd(open(path.c_str(), O_CREAT | O_WRONLY | O_CLOEXEC, 0600));
    char* label;
    if (fd != -1 && getfilecon(path.c_str(), &label) > 0) {
      *got = label;
      freecon(label);
    }
  };
  std::string a, b;
  std::thread t1(create, kShellData, "a", &a);
  std::thread t2(create, kAppData, "b", &b);
  t1.join();
  t2.join();
  pthread_barrier_destroy(&set);
  EXPECT_EQ(kShellData, a);
  EXPECT_EQ(kAppData, b);
}

TEST_F(libselinux_freebsd, setsockcreatecon) {
  ASSERT_EQ(0, setsockcreatecon(kApp));
  unique_fd s(socket(AF_UNIX, SOCK_STREAM | SOCK_CLOEXEC, 0));
  ASSERT_NE(-1, s.get());
  EXPECT_EQ("sebsd/u:r:untrusted_app:s0:c512+c768", SocketLabel(s.get()));
  ASSERT_EQ(0, setsockcreatecon(nullptr));
}

TEST_F(libselinux_freebsd, security_compute_av) {
  static const struct {
    const char* scon;
    const char* tcon;
    const char* tclass;
    access_vector_t allowed;
    access_vector_t auditdeny;
    unsigned int flags;
  } kDecisions[] = {
      {kShell, kShellData, "file", 0x3146e7f, 0xffffffff, 0},
      {kApp, kSystemFile, "file", 0x2044412, 0xffffffff, 0},
      {kApp, kShellData, "file", 0x1140457, 0xffffffff, 0},
      {kShell, kShell, "process", 0x2217ffd, 0xffffffff, 0},
      {"u:r:kernel:s0", "u:object_r:kernel:s0", "security", 0x400, 0xffffff7f, 0},
      {kSu, "u:object_r:kernel:s0", "security", 0, 0xffffe000, SELINUX_AVD_FLAGS_PERMISSIVE},
  };
  for (const auto& d : kDecisions) {
    SCOPED_TRACE(std::string(d.scon) + " " + d.tcon + " " + d.tclass);
    security_class_t tclass = string_to_security_class(d.tclass);
    ASSERT_NE(0, tclass);
    struct av_decision avd = {};
    ASSERT_EQ(0, security_compute_av_flags(d.scon, d.tcon, tclass, 1, &avd)) << strerror(errno);
    EXPECT_EQ(d.allowed, avd.allowed);
    EXPECT_EQ(0U, avd.auditallow);
    EXPECT_EQ(d.auditdeny, avd.auditdeny);
    EXPECT_EQ(d.flags, avd.flags);
  }

  EXPECT_EQ(0, selinux_check_access(kShell, kShellData, "file", "read", nullptr));
  // Android's policy denies unknown classes and permissions.
  EXPECT_EQ(1, security_deny_unknown());
  EXPECT_EQ(-1, selinux_check_access(kShell, kShellData, "no_such_class", "read", nullptr));
  EXPECT_EQ(-1, selinux_check_access(kShell, kShellData, "file", "no_such_perm", nullptr));
}

// Starnix's test policy handle_unknown_policy-allow allows them.
TEST_F(libselinux_freebsd, unknown_class_allowed) {
  std::string allow;
  std::string path = android::base::GetExecutableDirectory() + "/handle_unknown_policy-allow";
  ASSERT_TRUE(android::base::ReadFileToString(path, &allow)) << path;
  ASSERT_EQ(0, security_load_policy(allow.data(), allow.size())) << strerror(errno);
  auto android_policy = android::base::make_scope_guard(
      [this] { security_load_policy(policy_.data(), policy_.size()); });
  EXPECT_EQ(0, security_deny_unknown());
  EXPECT_EQ(0, selinux_check_access(kShell, kShellData, "no_such_class", "read", nullptr));
}

TEST_F(libselinux_freebsd, security_compute_create) {
  static const struct {
    const char* scon;
    const char* tcon;
    const char* tclass;
    const char* newcon;
  } kCreates[] = {
      {"u:r:kernel:s0", "u:object_r:init_exec:s0", "process", "u:r:init:s0"},
      {kShell, "u:object_r:tmpfs:s0", "file", "u:object_r:appdomain_tmpfs:s0"},
      {kShell, kShellData, "file", kShellData},
      {kApp, kAppData, "file", kAppData},
  };
  for (const auto& c : kCreates) {
    SCOPED_TRACE(std::string(c.scon) + " " + c.tcon + " " + c.tclass);
    char* con = nullptr;
    ASSERT_EQ(0, security_compute_create(c.scon, c.tcon, string_to_security_class(c.tclass), &con))
        << strerror(errno);
    EXPECT_STREQ(c.newcon, con);
    freecon(con);
  }
}

TEST_F(libselinux_freebsd, security_check_context) {
  EXPECT_EQ(0, security_check_context(kAppData));
  EXPECT_EQ(0, security_check_context("u:r:untrusted_app:s0:c1,c2,c3"));
  errno = 0;
  EXPECT_EQ(-1, security_check_context("u:r:untrusted_app:s0:c1+c2"));
  EXPECT_EQ(EINVAL, errno);
  errno = 0;
  EXPECT_EQ(-1, security_check_context("u:r:no_such_type:s0"));
  EXPECT_EQ(EINVAL, errno);

  char* con = nullptr;
  ASSERT_EQ(0, security_get_initial_context("kernel", &con));
  EXPECT_STREQ("u:r:kernel:s0", con);
  freecon(con);
  errno = 0;
  EXPECT_EQ(-1, security_get_initial_context("no_such_sid", &con));
  EXPECT_EQ(EINVAL, errno);
}

// The class and permission values of Android's policy: file is the sixth
// class, and read and write are the second and third permissions of the
// common permissions of files (AOSP's access_vectors).
TEST_F(libselinux_freebsd, string_to_security_class) {
  security_class_t file = string_to_security_class("file");
  EXPECT_EQ(6, file);
  EXPECT_EQ(file, mode_to_security_class(S_IFREG));
  EXPECT_STREQ("file", security_class_to_string(file));
  EXPECT_EQ(0x2U, string_to_av_perm(file, "read"));
  EXPECT_EQ(0x4U, string_to_av_perm(file, "write"));
  EXPECT_STREQ("read", security_av_perm_to_string(file, 0x2));
  errno = 0;
  EXPECT_EQ(0, string_to_security_class("no_such_class"));
  EXPECT_EQ(EINVAL, errno);
}

TEST_F(libselinux_freebsd, security_load_policy) {
  ASSERT_EQ(0, security_load_policy(policy_.data(), policy_.size()));
  std::string broken = policy_;
  broken[0] ^= 0xff;
  errno = 0;
  EXPECT_EQ(-1, security_load_policy(broken.data(), broken.size()));
  EXPECT_EQ(EINVAL, errno);
  broken = policy_.substr(0, policy_.size() / 2);
  errno = 0;
  EXPECT_EQ(-1, security_load_policy(broken.data(), broken.size()));
  EXPECT_EQ(EINVAL, errno);
  // A failed load keeps the policy.
  EXPECT_EQ(0, security_check_context(kShell));
}

TEST_F(libselinux_freebsd, selinux_status_open) {
  ASSERT_EQ(0, selinux_status_open(0));
  EXPECT_EQ(security_getenforce(), selinux_status_getenforce());
  EXPECT_EQ(security_deny_unknown(), selinux_status_deny_unknown());
  EXPECT_GE(selinux_status_policyload(), 1);
  selinux_status_close();
}

// A context longer than the first buffer of libselinux: getfilecon() and
// getpeercon() get ERANGE and ask again with the length.
TEST_F(libselinux_freebsd, long_context) {
  TemporaryFile tf;
  std::string file_con = LongContext("u:object_r:app_data_file:s0");
  ASSERT_GT(file_con.size(), 255U);
  ASSERT_EQ(0, setfilecon(tf.path, file_con.c_str())) << strerror(errno);
  char* con = nullptr;
  ASSERT_EQ(static_cast<int>(file_con.size() + 1), getfilecon(tf.path, &con));
  EXPECT_EQ(file_con, con);
  freecon(con);

  TemporaryDir dir;
  std::string path = std::string(dir.path) + "/s";
  struct sockaddr_un addr = {.sun_family = AF_UNIX};
  strlcpy(addr.sun_path, path.c_str(), sizeof(addr.sun_path));
  unique_fd server(socket(AF_UNIX, SOCK_STREAM | SOCK_CLOEXEC, 0));
  ASSERT_EQ(0, bind(server.get(), reinterpret_cast<sockaddr*>(&addr), sizeof(addr)));
  ASSERT_EQ(0, listen(server.get(), 1));
  std::string peer_con = LongContext("u:r:untrusted_app:s0");
  ASSERT_EQ(0, setsockcreatecon(peer_con.c_str()));
  unique_fd client(socket(AF_UNIX, SOCK_STREAM | SOCK_CLOEXEC, 0));
  ASSERT_EQ(0, setsockcreatecon(nullptr));
  ASSERT_EQ(0, connect(client.get(), reinterpret_cast<sockaddr*>(&addr), sizeof(addr)));
  unique_fd accepted(accept4(server.get(), nullptr, nullptr, SOCK_CLOEXEC));
  ASSERT_NE(-1, accepted.get());
  ASSERT_EQ(0, getpeercon(accepted.get(), &con)) << strerror(errno);
  EXPECT_EQ(peer_con, con);
  freecon(con);
}

// restorecon labels a tree from file_contexts and keeps a digest of the
// entries in each directory, an extattr of the security name space.  With
// the same digest, a second call does not relabel the tree.  The digest
// needs a disk file system: libselinux keeps none on tmpfs.
TEST_F(libselinux_freebsd, selinux_android_restorecon) {
  setenv("TMPDIR", "/data/local/tmp", 1);
  TemporaryDir dir;
  std::string sub = std::string(dir.path) + "/sub";
  ASSERT_EQ(0, mkdir(sub.c_str(), 0700));
  std::string file = sub + "/file";
  ASSERT_TRUE(android::base::WriteStringToFile("", file));

  TemporaryFile contexts;
  ASSERT_TRUE(android::base::WriteStringToFile(
      std::string(dir.path) + "(/.*)? " + kShellData + "\n" + sub + "(/.*)? " + kAppData + "\n",
      contexts.path));
  struct selinux_opt opts[] = {{SELABEL_OPT_PATH, contexts.path}};
  struct selabel_handle* handle = selabel_open(SELABEL_CTX_FILE, opts, 1);
  ASSERT_NE(nullptr, handle);
  selinux_android_set_sehandle(handle);
  ASSERT_EQ(0, selinux_android_restorecon(dir.path, SELINUX_ANDROID_RESTORECON_RECURSE));

  char* con = nullptr;
  ASSERT_GT(getfilecon(dir.path, &con), 0);
  EXPECT_STREQ(kShellData, con);
  freecon(con);
  ASSERT_GT(getfilecon(file.c_str(), &con), 0);
  EXPECT_STREQ(kAppData, con);
  freecon(con);
  char digest[20];
  EXPECT_EQ(static_cast<ssize_t>(sizeof(digest)),
            getxattr(dir.path, "security.sehash", digest, sizeof(digest)))
      << strerror(errno);
  EXPECT_EQ(static_cast<ssize_t>(sizeof(digest)),
            getxattr(sub.c_str(), "security.sehash", digest, sizeof(digest)))
      << strerror(errno);

  ASSERT_EQ(0, setfilecon(file.c_str(), kShellData));
  ASSERT_EQ(0, selinux_android_restorecon(dir.path, SELINUX_ANDROID_RESTORECON_RECURSE));
  ASSERT_GT(getfilecon(file.c_str(), &con), 0);
  EXPECT_STREQ(kShellData, con);
  freecon(con);
}

TEST_F(libselinux_freebsd, file_contexts_lookup) {
  std::string path =
      android::base::GetExecutableDirectory() + "/libselinux_freebsd_test.file_contexts";
  struct selinux_opt opts[] = {{SELABEL_OPT_PATH, path.c_str()}};
  struct selabel_handle* handle = selabel_open(SELABEL_CTX_FILE, opts, 1);
  ASSERT_NE(nullptr, handle);

  char* con = nullptr;
  ASSERT_EQ(0, selabel_lookup(handle, &con, "/data/local/tmp/file", S_IFREG));
  EXPECT_STREQ("u:object_r:shell_data_file:s0", con);
  freecon(con);

  con = nullptr;
  ASSERT_EQ(0, selabel_lookup(handle, &con, "/data/system", S_IFDIR));
  EXPECT_STREQ("u:object_r:system_data_file:s0", con);
  freecon(con);

  selabel_close(handle);
}
