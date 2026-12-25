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

/*
 * The NBD server of the nbd-client test.  As toybox nbd-server does, it
 * serves FILE on its standard input and output, so it runs behind "nc -l".
 * It sends the "oldstyle" handshake with the size of FILE and the flags
 * "has flags" and "flush", then answers read, write and flush requests one
 * at a time, with TCP_NODELAY on the socket.  A disconnect request or the
 * end of the input ends it with exit 0.  It takes no trim request, so
 * nbd-client gives EOPNOTSUPP for a delete.
 */

#include <sys/types.h>
#include <sys/socket.h>
#include <sys/stat.h>

#include <netinet/in.h>
#include <netinet/tcp.h>

#include <endian.h>
#include <err.h>
#include <fcntl.h>
#include <stdbool.h>
#include <stdint.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>

#define	NBD_CLISERV_MAGIC	0x00420281861253ULL
#define	NBD_REQUEST_MAGIC	0x25609513
#define	NBD_REPLY_MAGIC		0x67446698
#define	NBD_FLAG_HAS_FLAGS	0x1
#define	NBD_FLAG_SEND_FLUSH	0x4
#define	NBD_CMD_READ		0
#define	NBD_CMD_WRITE		1
#define	NBD_CMD_DISC		2
#define	NBD_CMD_FLUSH		3
#define	NBD_EIO			5
#define	NBD_MAX_LENGTH		(32 * 1024 * 1024)

struct nbd_hello {
	char		magic[8];
	uint64_t	cliserv;
	uint64_t	size;
	uint32_t	flags;
	char		zero[124];
} __packed;

struct nbd_request {
	uint32_t	magic;
	uint16_t	flags;
	uint16_t	type;
	uint64_t	handle;
	uint64_t	offset;
	uint32_t	length;
} __packed;

struct nbd_reply {
	uint32_t	magic;
	uint32_t	error;
	uint64_t	handle;
};

static bool	read_all(int fd, void *buf, size_t len);
static void	write_all(int fd, const void *buf, size_t len);

static bool
read_all(int fd, void *buf, size_t len)
{
	char *p;
	ssize_t n;

	for (p = buf; len > 0; p += n, len -= n) {
		n = read(fd, p, len);
		if (n == -1)
			err(1, "read");
		if (n == 0)
			return (false);
	}
	return (true);
}

static void
write_all(int fd, const void *buf, size_t len)
{
	const char *p;
	ssize_t n;

	for (p = buf; len > 0; p += n, len -= n) {
		n = write(fd, p, len);
		if (n == -1)
			err(1, "write");
	}
}

int
main(int argc, char **argv)
{
	struct nbd_hello hello;
	struct nbd_request req;
	struct nbd_reply rep;
	struct stat sb;
	off_t offset;
	char *buf;
	uint32_t error, length;
	int fd, one;
	uint16_t type;

	if (argc != 2)
		errx(1, "usage: nbd_test_server file");
	if ((fd = open(argv[1], O_RDWR)) == -1 || fstat(fd, &sb) != 0)
		err(1, "%s", argv[1]);
	if ((buf = malloc(NBD_MAX_LENGTH)) == NULL)
		err(1, "malloc");
	one = 1;
	(void)setsockopt(STDOUT_FILENO, IPPROTO_TCP, TCP_NODELAY, &one,
	    sizeof(one));

	memset(&hello, 0, sizeof(hello));
	memcpy(hello.magic, "NBDMAGIC", sizeof(hello.magic));
	hello.cliserv = htobe64(NBD_CLISERV_MAGIC);
	hello.size = htobe64(sb.st_size);
	hello.flags = htobe32(NBD_FLAG_HAS_FLAGS | NBD_FLAG_SEND_FLUSH);
	write_all(STDOUT_FILENO, &hello, sizeof(hello));

	while (read_all(STDIN_FILENO, &req, sizeof(req))) {
		if (be32toh(req.magic) != NBD_REQUEST_MAGIC)
			errx(1, "bad request magic");
		type = be16toh(req.type);
		offset = be64toh(req.offset);
		length = be32toh(req.length);
		if (type == NBD_CMD_DISC)
			break;
		if (type > NBD_CMD_FLUSH || length > NBD_MAX_LENGTH)
			errx(1, "request %u of %u bytes", type, length);
		error = 0;
		switch (type) {
		case NBD_CMD_READ:
			if (pread(fd, buf, length, offset) != (ssize_t)length)
				error = NBD_EIO;
			break;
		case NBD_CMD_WRITE:
			if (!read_all(STDIN_FILENO, buf, length))
				errx(1, "short write request");
			if (pwrite(fd, buf, length, offset) != (ssize_t)length)
				error = NBD_EIO;
			break;
		case NBD_CMD_FLUSH:
			if (fsync(fd) != 0)
				error = NBD_EIO;
			break;
		}
		rep.magic = htobe32(NBD_REPLY_MAGIC);
		rep.error = htobe32(error);
		rep.handle = req.handle;
		write_all(STDOUT_FILENO, &rep, sizeof(rep));
		if (type == NBD_CMD_READ && error == 0)
			write_all(STDOUT_FILENO, buf, length);
	}
	return (0);
}
