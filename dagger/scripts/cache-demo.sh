#!/usr/bin/env bash
# Runs `app-base check` on a copy of the spa fixture through a toolchain
# entry, then edits a README, a Go file and a .tsx file in turn, printing
# the wall time and the execs that ran (not CACHED) for each step.
set -euo pipefail

root=$(cd "$(dirname "$0")/../.." && pwd)
work="$root/tmp/cache-demo"
rm -rf "$work" && mkdir -p "$work"
trap 'rm -rf "$work"' EXIT

cp -R "$root/dagger/testdata/spa/." "$work/"
cat > "$work/dagger.json" <<JSON
{"name": "cache-demo", "engineVersion": "v0.21.12",
 "toolchains": [{"name": "app-base", "source": "../../dagger",
   "customizations": [{"argument": "source", "defaultPath": "/tmp/cache-demo"}]}]}
JSON

step() {
  local name=$1 log="$work/.$1.log" start end
  start=$(perl -MTime::HiRes=time -e 'printf "%.1f", time')
  (cd "$work" && dagger --progress=plain call app-base check >"$log" 2>&1)
  end=$(perl -MTime::HiRes=time -e 'printf "%.1f", time')
  printf '%-10s %5.1fs  ran:' "$name" "$(perl -e "print $end - $start")"
  sed 's/\x1b\[[0-9;]*m//g' "$log" | awk '
    match($0, /^[0-9]+/) { id = substr($0, RSTART, RLENGTH) }
    /withExec / && !/Container.withExec/ { sub(/.*withExec /, ""); cmd[id] = $0; next }
    /Container.withExec DONE/ && (id in cmd) { ran[cmd[id]] = 1 }
    END { n = 0; for (c in ran) { printf " [%s]", c; n++ } if (n == 0) printf " nothing" }'
  echo
}

step warm-up
step no-change
echo "demo edit" >> "$work/README.md"
step readme
sed -i.bak 's/"listen address"/"listen address (demo)"/' "$work/cmd/spa-fixture/main.go" && rm "$work/cmd/spa-fixture/main.go.bak"
step go
printf '// demo edit\n' | cat - "$work/frontend/src/App.tsx" > "$work/App.tsx" && mv "$work/App.tsx" "$work/frontend/src/App.tsx"
step tsx
