#!/usr/bin/env bash

# Copyright 2021 The CloudEvents Authors
# SPDX-License-Identifier: Apache-2.0

set -o errexit
set -o nounset

failed=""

for gomodule in $(find . | grep "go\.mod" | awk '{gsub(/\/go.mod/,""); print $0}' | grep -v "./test" | grep -v "./conformance")
do
  echo
  echo --- Building $gomodule ---
  echo
  pushd $gomodule

  tags="$(grep -I  -r '// +build' . | cut -f3 -d' ' | sort | uniq | grep -v '^!' | tr '\n' ' ')"

  echo "Building with tags: ${tags}"
  # pipefail stays in this subshell: the tags pipeline above exits 1 in modules without tags.
  # grep exits 1 when it filters every line, which is not a failure.
  if ! (set -o pipefail; go test -vet=off -tags "${tags}" -run=^$ ./... | { grep -v "no test" || [ $? -eq 1 ]; }); then
    failed="${failed} ${gomodule}"
  fi

  popd
done

if [ -n "${failed}" ]; then
  echo
  echo "--- Build failed in:${failed} ---"
  exit 1
fi
