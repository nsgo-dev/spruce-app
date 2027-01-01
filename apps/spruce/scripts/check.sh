#!/usr/bin/env bash
# check.sh runs the acceptance checks every part of the NSGo migration must pass (DESIGN.md section 6), or only the parts named as arguments, which CI runs on machines of their own:
#
#   static    gofmt, vet and build for macOS and Windows on arm64 and amd64 without cgo, golangci-lint for both, and nsgo check; any system can run it
#   race      the tests of every package but the app's own with the race detector
#   screens   the tests of the app's own package, mostly its headless screens, with the race detector
#   headless  every test by nsgo test, without the race detector
#
# Run it from anywhere; it stops at the first failure with its exit code.
set -euo pipefail
cd "$(dirname "$0")/.."

static() {
  local unformatted t arch
  unformatted=$(git ls-files -z '*.go' | xargs -0 gofmt -l)
  if [ -n "$unformatted" ]; then
    echo "check: gofmt would change:" >&2
    echo "$unformatted" >&2
    exit 1
  fi

  for t in darwin/arm64 darwin/amd64 windows/amd64 windows/arm64; do
    echo "check: vet and build $t"
    GOOS=${t%/*} GOARCH=${t#*/} CGO_ENABLED=0 go vet ./...
    GOOS=${t%/*} GOARCH=${t#*/} CGO_ENABLED=0 go build -o /dev/null .
  done

  # Only the monitor and its dependencies run on Linux. The full module also contains platform-specific cleaners and elevated helpers.
  for arch in amd64 arm64; do
    echo "check: Linux monitor $arch"
    (
      export GOOS=linux GOARCH="$arch" CGO_ENABLED=0
      go vet main_linux.go
      go vet ./internal/engine/{sysinfo,procaction,health} ./internal/ui/{kit,nav,pages/health}
      go build -o /dev/null .
    )
  done

  echo "check: golangci-lint (darwin, windows)"
  # Runs that overlap (several checkouts or worktrees on one machine) share golangci-lint's lock, which fails a second instance outright; --allow-serial-runners has it wait its turn instead.
  GOOS=darwin CGO_ENABLED=0 golangci-lint run --allow-serial-runners ./...
  GOOS=windows CGO_ENABLED=0 golangci-lint run --allow-serial-runners ./...

  echo "check: nsgo check"
  go tool nsgo check -target macos_arm64,macos_x64,windows_x64,windows_arm64
}

race() {
  echo "check: go test -race"
  go list ./... | grep -vxF "$(go list .)" | xargs go test -race -timeout 25m
}

# The screen tests run one after another in one process, which took half of the whole check, so each test gets a process of its own, as many at a time as there are processors. The 3,000-row long-list one skips itself under the race detector (it alone took up to 25 minutes on a loaded machine); headless runs it. An empty list of tests fails rather than passing with nothing run.
screens() {
  echo "check: screen tests -race"
  local dir status=0
  dir=$(mktemp -d)
  go test -race -c -o "$dir/spruce.test" .
  "$dir/spruce.test" -test.list '^(Test|Example|Fuzz)' > "$dir/tests"
  [ -s "$dir/tests" ]
  # shellcheck disable=SC2016 # expanded by the inner shell
  xargs -P "$(getconf _NPROCESSORS_ONLN)" -n 1 bash -c '
    start=$SECONDS
    if out=$("$0" -test.timeout 25m -test.v -test.run "^$1\$" 2>&1); then
      echo "ok    $1 ($((SECONDS - start))s)"
    else
      printf "FAIL  %s\n%s\n" "$1" "$out"
      exit 1
    fi' "$dir/spruce.test" < "$dir/tests" || status=1
  rm -rf "$dir"
  return "$status"
}

headless() {
  echo "check: nsgo test (headless)"
  go tool nsgo test ./...
}

if [ $# -eq 0 ]; then
  set -- static race screens headless
fi
for part; do
  case $part in
    static | race | screens | headless) "$part" ;;
    *)
      echo "check: no part named $part: static, race, screens or headless" >&2
      exit 2
      ;;
  esac
done

echo "check: ok"
