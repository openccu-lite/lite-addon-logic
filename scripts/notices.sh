#!/bin/sh
#
#   Writes the package's THIRD_PARTY_NOTICES to stdout: the Go toolchain's licence (the runtime
#   and standard library are in the binary), every Go module the daemon links, each with its
#   licence files, and the page's notices that the build wrote (ui/dist/THIRD_PARTY_NOTICES.txt:
#   every npm package with a file in the bundle). A module without a licence file in its module
#   directory takes the copy in scripts/licenses/ (its path with / as _); one without either fails.
#
#     scripts/notices.sh > addon/logic/THIRD_PARTY_NOTICES
#
set -e
cd "$(dirname "$0")/.."
GO=${GO:-go}
UI=${UI_NOTICES:-ui/dist/THIRD_PARTY_NOTICES.txt}
test -s "$UI" || { echo "notices: $UI is missing (npm run build first)" >&2; exit 1; }

line() { printf '%s\n' "=============================================================================="; }

echo "Third-party notices of lite-addon-logic"
echo
echo "The addon's own code is under its LICENSE. It contains the software below, each under its own licence."
echo
line
echo "Go $($GO env GOVERSION | sed 's/^go//') (runtime and standard library)"
echo "Source: https://go.dev"
echo
echo "--- LICENSE"
echo
cat "$($GO env GOROOT)/LICENSE"
echo
$GO list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}} {{.Dir}}{{end}}{{end}}' ./cmd/logic | sort -u |
while read -r path version dir; do
    line
    echo "$path $version"
    echo "Source: https://$path"
    found=
    for f in $(ls "$dir" | grep -i -E '^(licen[cs]e|copying|notice)(\.(md|txt))?$' | sort); do
        echo
        echo "--- $f"
        echo
        cat "$dir/$f"
        found=1
    done
    if [ -z "$found" ]; then
        copy="scripts/licenses/$(echo "$path" | tr / _).LICENSE"
        test -f "$copy" || { echo "notices: $path has no licence file" >&2; exit 1; }
        echo
        echo "--- LICENSE (of the repository; the module directory has none)"
        echo
        cat "$copy"
    fi
    echo
done
cat "$UI"
