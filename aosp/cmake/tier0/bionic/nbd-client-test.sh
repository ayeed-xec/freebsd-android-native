#!/bin/sh
#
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
# usage: nbd-client-test.sh [-k geom_gate.ko] build
#
# The test of toybox nbd-client on GEOM Gate, on the dev VM, with the
# tier-0 build tree "build".  First nbd_test_server answers a file of
# requests on the host.  Then, in the bionic_tests jail as root,
# nbd-client gives an error while geom_gate.ko is not loaded.
#
# WARNING: -k loads a kernel module.  Take a VM snapshot first, and give
# the module that was built for the booted kernel.
#
# With -k the script loads the module when it is not loaded.  As the user
# without privilege, nbd-client cannot open /dev/ggctl.  As root, nbd-client
# serves /dev/nbd0 from nbd_test_server behind nc: 16 MiB written with dd
# read back the same and are in the server file, blkdiscard gives
# EOPNOTSUPP, and after SIGTERM /dev/nbd0 is gone.  At the end the script
# unloads the module that it loaded.

set -u

# Other build trees in the VM use the same jail and Android root.
if [ -z "${JAIL_LOCKED:-}" ]; then
	JAIL_LOCKED=1 exec lockf -k /tmp/bionic_tests.lock sh "$0" "$@"
fi
module=
while getopts k: opt; do
	case $opt in
	k)	module=$OPTARG ;;
	*)	echo "usage: nbd-client-test.sh [-k geom_gate.ko] build" >&2
		exit 1 ;;
	esac
done
shift $((OPTIND - 1))
if [ $# -ne 1 ]; then
	echo "usage: nbd-client-test.sh [-k geom_gate.ko] build" >&2
	exit 1
fi
build=$1
conf=$build/bionic-tests-jail.conf
root=$(sed -n 's/^ANDROID_JAIL_ROOT:PATH=//p' "$build/CMakeCache.txt")
if [ "$(sysctl -n kern.bootfile)" = /boot/kernel/kernel ]; then
	echo "the jail needs a fork kernel with rfork_ids(2)" >&2
	exit 1
fi
mdo true || exit 1

step() { echo "== $*"; }
# A command in the jail, as root or as the user of $ju.
j() { mdo jexec -u "${ju:-root}" bionic_tests /system/bin/sh -c "$*"; }
# be N V: V as N bytes, most significant byte first.
be()
{
	_n=$1 _v=$2 _s=
	while [ "$_n" -gt 0 ]; do
		_s=$(printf '\\%03o' $((_v % 256)))$_s
		_v=$((_v / 256)) _n=$((_n - 1))
	done
	printf "$_s"
}
# An NBD request: type, handle, offset, length.
req()
{
	printf '\045\140\225\023\000\000'
	be 2 "$1"; be 8 "$2"; be 8 "$3"; be 4 "$4"
}
# An NBD reply without error: handle.
rep() { printf '\147\104\146\230\000\000\000\000'; be 8 "$1"; }

tmp=$(mktemp -d /tmp/nbd-client-test.XXXXXX) || exit 1
loaded=
cleanup()
{
	mdo jail -q -f "$conf" -r bionic_tests 2>/dev/null
	if [ -n "$loaded" ]; then
		mdo kldunload geom_gate && echo "geom_gate unloaded"
	fi
	rm -rf "$tmp"
}
trap cleanup EXIT
trap 'exit 1' HUP INT TERM

step "nbd_test_server: write, flush, read and disconnect on the host"
dd if=/dev/zero of="$tmp/img" bs=1m count=1 2>/dev/null
dd if=/dev/random of="$tmp/data" bs=512 count=1 2>/dev/null
{ req 1 1 512 512; cat "$tmp/data"; req 3 2 0 0; req 0 3 512 512
    req 2 4 0 0; } > "$tmp/in"
{ printf 'NBDMAGIC\000\000\102\002\201\206\022\123'; be 8 1048576
    be 4 5; dd if=/dev/zero bs=124 count=1 2>/dev/null; rep 1; rep 2
    rep 3; cat "$tmp/data"; } > "$tmp/expect"
timeout 30 "$build/nbd_test_server" "$tmp/img" < "$tmp/in" > "$tmp/out"
echo "exit=$?"
cmp "$tmp/expect" "$tmp/out" && echo "the replies are correct"
dd if="$tmp/img" bs=512 skip=1 count=1 2>/dev/null | cmp - "$tmp/data" &&
    echo "the file has the data"

step "jail with devfs ruleset 4242"
mdo jail -q -f "$conf" -r bionic_tests 2>/dev/null
mdo jail -q -f "$conf" -c bionic_tests || exit 1
mdo install -m 0755 "$build/nbd_test_server" "$root/data/local/tmp/"
if ! kldstat -q -m g_gate; then
	step "nbd-client without geom_gate.ko"
	j 'nbd-client -n 127.0.0.1 10809 /dev/nbd0; echo exit=$?'
	[ -n "$module" ] || exit 0
	step "load $module"
	mdo kldload "$module" || exit 1
	loaded=1
fi

step "nbd-client as the user without privilege"
j 'ls -l /dev/ggctl'
ju=$(id -un)
j 'nbd-client -n 127.0.0.1 10809 /dev/nbd0; echo exit=$?'
ju=

step "nbd-client as root"
j 'cd /data/local/tmp || exit 1
    dd if=/dev/zero of=nbd.img bs=1m count=64 2>/dev/null
    dd if=/dev/random of=in bs=1m count=16 2>/dev/null
    nc -s 127.0.0.1 -p 10809 -l ./nbd_test_server nbd.img &
    sleep 1
    nbd-client -n 127.0.0.1 10809 /dev/nbd0 &
    client=$!
    (sleep 120; kill -TERM $client) 2>/dev/null &
    alarm=$!
    i=0
    while [ ! -e /dev/nbd0 ] && [ $i -lt 50 ]; do sleep 0.1; i=$((i + 1)); done
    ls -l /dev/nbd0
    echo "size $(blockdev --getsize64 /dev/nbd0)"
    dd if=in of=/dev/nbd0 bs=1m conv=fsync 2>&1 | tail -1
    dd if=/dev/nbd0 of=out bs=1m count=16 2>&1 | tail -1
    cmp in out && echo "the device reads back the data"
    dd if=nbd.img of=img bs=1m count=16 2>/dev/null
    cmp in img && echo "the server file has the data"
    blkdiscard /dev/nbd0; echo "blkdiscard exit=$?"
    kill -TERM $client; wait $client; echo "nbd-client exit=$?"
    kill $alarm
    sleep 1
    ls /dev/nbd0
    pgrep -l -f nbd_test_server || echo "the server is gone"
    rm -f nbd.img in out img nbd_test_server'
