#!/bin/sh
# The quick tests (go test -short, through scripts/go-test.sh) on the
# system it runs on, without the tests scripts/os-skip/<GOOS>.txt lists:
# those fail there for a reason of the platform and are to be fixed.
# The nightly and Release workflows run it on Windows and macOS; on Linux
# nothing is skipped and it is make test-fast: the light part (no HEAVY
# test), under -short.
#
# SYSTEM names the lists to use in place of this system's. The macOS runner
# is arm64, whose fused multiply-add moves the last bits of the kernel's
# arithmetic; its tests run on Linux too, with qemu-user:
#     SYSTEM="darwin qemu" CGO_ENABLED=0 GOARCH=arm64 scripts/test-os.sh -exec qemu-aarch64
#
# Usage:
#     scripts/test-os.sh [go test flags]
set -eu
cd "$(dirname "$0")/.."

lists=""
for system in ${SYSTEM:-$(go env GOOS)}; do
	list=scripts/os-skip/$system.txt
	if [ -f "$list" ]; then
		lists="$lists $list"
	elif [ -n "${SYSTEM:-}" ]; then
		echo "test-os.sh: no $list" >&2
		exit 2
	fi
done
skip=""
if [ -n "$lists" ]; then
	skip=$(sed -e 's/#.*//' -e 's/[[:space:]]//g' $lists | grep -v '^$' | paste -sd '|' -)
fi
if [ -n "$skip" ]; then
	echo "skipping, as$lists lists: $skip"
	SKIP="^($skip)\$"
	export SKIP
fi
TESTS=light exec scripts/go-test.sh -short "$@"
