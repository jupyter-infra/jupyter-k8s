#!/usr/bin/env bash
# Copyright (c) Amazon Web Services
# Distributed under the terms of the MIT license
#
# Splits the e2e suite into the shards defined in test/e2e/shards.json.
#
# Usage:
#   hack/e2e-shards.sh matrix                 # JSON array of shard names, for a GitHub Actions matrix
#   hack/e2e-shards.sh args <shard>           # Ginkgo file filters that select the shard, one per line
#   hack/e2e-shards.sh run <shard> [args...]  # go test the shard; extra args are passed to go test
#   hack/e2e-shards.sh check                  # verify the shards run every spec exactly once (no cluster needed)
#
# A shard runs the files it lists. The catchAll shard instead skips every file the other shards
# list, so it also runs any test file no shard lists: a new test file can never be left out.

set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
E2E_DIR="${ROOT}/test/e2e"
SHARDS_FILE="${E2E_DIR}/shards.json"

die() {
	echo "error: $*" >&2
	exit 1
}

command -v jq >/dev/null 2>&1 || die "jq is required"

# file_regex turns a test file name into a Ginkgo file filter that matches that file only.
file_regex() {
	local escaped="${1//./\\.}"
	echo "/${escaped}\$"
}

shard_names() {
	jq -r '.shards[].name' "${SHARDS_FILE}"
}

shard_exists() {
	jq -e --arg n "$1" 'any(.shards[]; .name == $n)' "${SHARDS_FILE}" >/dev/null
}

# shard_args prints the Ginkgo flags that select a shard, one per line.
shard_args() {
	local name="$1"
	shard_exists "${name}" || die "unknown shard '${name}' (known: $(shard_names | tr '\n' ' '))"

	local catch_all
	catch_all="$(jq -r --arg n "${name}" '.shards[] | select(.name == $n) | .catchAll // false' "${SHARDS_FILE}")"

	local f
	if [ "${catch_all}" = "true" ]; then
		while IFS= read -r f; do
			echo "-ginkgo.skip-file=$(file_regex "${f}")"
		done < <(jq -r --arg n "${name}" '.shards[] | select(.name != $n) | .files[]' "${SHARDS_FILE}")
	else
		while IFS= read -r f; do
			echo "-ginkgo.focus-file=$(file_regex "${f}")"
		done < <(jq -r --arg n "${name}" '.shards[] | select(.name == $n) | .files[]' "${SHARDS_FILE}")
	fi
}

cmd_matrix() {
	jq -c '[.shards[].name]' "${SHARDS_FILE}"
}

cmd_args() {
	[ $# -eq 1 ] || die "usage: $0 args <shard>"
	shard_args "$1"
}

cmd_run() {
	[ $# -ge 1 ] || die "usage: $0 run <shard> [go test args...]"
	local name="$1"
	shift
	local filters=() line
	while IFS= read -r line; do filters+=("${line}"); done < <(shard_args "${name}")
	echo "Running e2e shard '${name}'"
	cd "${ROOT}"
	exec go test -tags=e2e ./test/e2e/ "$@" "${filters[@]}"
}

# dry_run lists the specs a set of Ginkgo filters selects, one "file:line text" per line.
dry_run() {
	local bin="$1" report="$2"
	shift 2
	(cd "${E2E_DIR}" && "${bin}" -ginkgo.dry-run -ginkgo.json-report="${report}" "$@" >/dev/null) ||
		die "dry run failed: $*"
	jq -r '.[0].SpecReports[]
		| select(.LeafNodeType == "It" and .State == "passed")
		| "\(.LeafNodeLocation.FileName | split("/") | last):\(.LeafNodeLocation.LineNumber) \(.ContainerHierarchyTexts + [.LeafNodeText] | join(" "))"' \
		"${report}"
}

cmd_check() {
	local failed=0

	echo "Checking ${SHARDS_FILE#"${ROOT}"/}..."

	local catch_alls
	catch_alls="$(jq '[.shards[] | select(.catchAll == true)] | length' "${SHARDS_FILE}")"
	if [ "${catch_alls}" != "1" ]; then
		echo "FAIL: expected exactly one catchAll shard, found ${catch_alls}"
		failed=1
	fi

	local dup
	dup="$(jq -r '.shards[].name' "${SHARDS_FILE}" | sort | uniq -d)"
	if [ -n "${dup}" ]; then
		echo "FAIL: duplicate shard names: ${dup}"
		failed=1
	fi

	dup="$(jq -r '.shards[].files[]' "${SHARDS_FILE}" | sort | uniq -d)"
	if [ -n "${dup}" ]; then
		echo "FAIL: files listed in more than one shard: ${dup}"
		failed=1
	fi

	local f
	while IFS= read -r f; do
		if [ ! -f "${E2E_DIR}/${f}" ]; then
			echo "FAIL: ${f} is listed in shards.json but does not exist"
			failed=1
		fi
	done < <(jq -r '.shards[].files[]' "${SHARDS_FILE}")

	local unlisted
	unlisted="$(comm -23 \
		<(cd "${E2E_DIR}" && ls -- *_test.go | grep -v '^e2e_suite_test.go$' | sort) \
		<(jq -r '.shards[].files[]' "${SHARDS_FILE}" | sort))"
	if [ -n "${unlisted}" ]; then
		echo "NOTE: these files run in the catchAll shard; list them in a shard to balance run times:"
		echo "${unlisted}" | sed 's/^/  /'
	fi

	[ "${failed}" -eq 0 ] || exit 1

	# Not local: the EXIT trap runs after this function returns.
	E2E_SHARDS_TMP="$(mktemp -d)"
	local tmp="${E2E_SHARDS_TMP}"
	trap 'rm -rf "${E2E_SHARDS_TMP}"' EXIT

	echo "Compiling the e2e suite..."
	(cd "${ROOT}" && go test -c -tags=e2e -o "${tmp}/e2e.test" ./test/e2e/)

	dry_run "${tmp}/e2e.test" "${tmp}/all.json" | sort >"${tmp}/all.txt"

	local name line filters=()
	: >"${tmp}/sharded.txt"
	while IFS= read -r name; do
		filters=()
		while IFS= read -r line; do filters+=("${line}"); done < <(shard_args "${name}")
		dry_run "${tmp}/e2e.test" "${tmp}/${name}.json" "${filters[@]}" >"${tmp}/${name}.txt"
		printf '  %-12s %4d specs\n' "${name}" "$(wc -l <"${tmp}/${name}.txt")"
		cat "${tmp}/${name}.txt" >>"${tmp}/sharded.txt"
	done < <(shard_names)
	sort -o "${tmp}/sharded.txt" "${tmp}/sharded.txt"
	printf '  %-12s %4d specs\n' "suite" "$(wc -l <"${tmp}/all.txt")"

	local missing duplicated
	missing="$(comm -23 "${tmp}/all.txt" <(sort -u "${tmp}/sharded.txt"))"
	duplicated="$(uniq -d "${tmp}/sharded.txt")"
	if [ -n "${missing}" ]; then
		echo "FAIL: specs no shard runs:"
		echo "${missing}" | sed 's/^/  /'
		failed=1
	fi
	if [ -n "${duplicated}" ]; then
		echo "FAIL: specs more than one shard runs:"
		echo "${duplicated}" | sed 's/^/  /'
		failed=1
	fi
	if ! cmp -s "${tmp}/all.txt" "${tmp}/sharded.txt" && [ "${failed}" -eq 0 ]; then
		echo "FAIL: the shards do not add up to the suite"
		failed=1
	fi

	[ "${failed}" -eq 0 ] || exit 1
	echo "OK: the shards run every spec exactly once"
}

case "${1:-}" in
matrix) shift && cmd_matrix "$@" ;;
args) shift && cmd_args "$@" ;;
run) shift && cmd_run "$@" ;;
check) shift && cmd_check "$@" ;;
*) die "usage: $0 {matrix|args <shard>|run <shard> [args...]|check}" ;;
esac
