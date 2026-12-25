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

// The read of the AVC records of mac_sebsd(4) in logd's LogAudit.  The
// kernel sends each record as one generic netlink message, and one read of
// a netlink(4) socket gives each queued message that fits in the buffer.  A
// unix stream socket also keeps no message boundaries for the reader, so the
// test queues two records on it and lets LogAudit read once.

#include <linux/genetlink.h>
#include <linux/netlink.h>
#include <security/mac_sebsd/mac_sebsd.h>
#include <string.h>
#include <sys/socket.h>

#include <string>
#include <vector>

#include <android-base/unique_fd.h>
#include <gtest/gtest.h>
#include <private/android_logger.h>
#include <sysutils/SocketClient.h>

#include "LogAudit.h"

using android::base::unique_fd;

// LogAudit asks for the name of an application uid only.  logd's own unit
// tests define it in the same way.
char* android::uidToName(uid_t) {
  return nullptr;
}

// Keeps the text of each event that LogAudit logs.
class EventTexts : public LogBuffer {
 public:
  void Init() override {}
  int Log(log_id_t log_id, log_time, uid_t, pid_t, pid_t, const char* msg,
          uint16_t len) override {
    if (log_id == LOG_ID_EVENTS) {
      auto event = reinterpret_cast<const android_log_event_string_t*>(msg);
      texts.emplace_back(event->data, len - sizeof(*event));
    }
    return len;
  }
  std::unique_ptr<FlushToState> CreateFlushToState(uint64_t, LogMask)
      REQUIRES(logd_lock) override {
    return nullptr;
  }
  bool FlushTo(LogWriter*, FlushToState&,
               const std::function<FilterResult(log_id_t, pid_t, uint64_t, log_time)>&)
      REQUIRES(logd_lock) override {
    return false;
  }
  bool Clear(log_id_t, uid_t) override { return false; }
  size_t GetSize(log_id_t) override { return 0; }
  bool SetSize(log_id_t, size_t) override { return false; }
  uint64_t sequence() const override { return 0; }

  std::vector<std::string> texts;
};

class AuditReader : public LogAudit {
 public:
  explicit AuditReader(LogBuffer* buf) : LogAudit(buf, -1) {}
  using LogAudit::onDataAvailable;
};

// One record as mac_sebsd(4) sends it: the text with its NUL in the
// attribute SEBSD_NLA_TEXT.
static std::string Record(const std::string& text) {
  size_t attr_len = NLA_HDRLEN + text.size() + 1;
  std::string record(NLMSG_LENGTH(GENL_HDRLEN + NLA_ALIGN(attr_len)), '\0');
  auto hdr = reinterpret_cast<nlmsghdr*>(record.data());
  hdr->nlmsg_len = record.size();
  auto attr = reinterpret_cast<nlattr*>(record.data() + NLMSG_HDRLEN + GENL_HDRLEN);
  attr->nla_len = attr_len;
  attr->nla_type = SEBSD_NLA_TEXT;
  memcpy(reinterpret_cast<char*>(attr) + NLA_HDRLEN, text.c_str(), text.size() + 1);
  return record;
}

TEST(logd_audit, two_records_in_one_read) {
  std::vector<std::string> records = {
      "avc: denied { read } for comm=\"cat\" name=\"a\" scontext=u:r:shell:s0 "
      "tcontext=u:object_r:system_file:s0 tclass=file permissive=1",
      "avc: denied { write } for comm=\"cat\" name=\"b\" scontext=u:r:shell:s0 "
      "tcontext=u:object_r:system_file:s0 tclass=file permissive=1",
  };
  int fds[2];
  ASSERT_EQ(0, socketpair(AF_UNIX, SOCK_STREAM | SOCK_CLOEXEC, 0, fds));
  unique_fd reader(fds[0]);
  unique_fd writer(fds[1]);
  for (const auto& text : records) {
    std::string record = Record(text);
    ASSERT_EQ(static_cast<ssize_t>(record.size()),
              send(writer.get(), record.data(), record.size(), 0));
  }

  EventTexts events;
  AuditReader audit(&events);
  SocketClient client(reader.get(), false);
  ASSERT_TRUE(audit.onDataAvailable(&client));
  EXPECT_EQ(records, events.texts);
}
