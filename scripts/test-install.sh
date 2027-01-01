#!/bin/sh
set -eu
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export HOME="$tmp/example home"
mkdir -p "$HOME" "$tmp/release"
cp scripts/install.sh "$tmp/release/"
run_install() {
    sh "$tmp/release/install.sh" >/dev/null 2>&1
}
if run_install; then exit 1; fi
printf '#!/bin/sh\nexit 0\n' > "$tmp/release/guaita"
chmod +x "$tmp/release/guaita"
run_install
target="$HOME/.local/bin/guaita"
test -x "$target"
cmp "$tmp/release/guaita" "$target"
echo updated >> "$tmp/release/guaita"
if run_install; then exit 1; fi
test "$(tail -1 "$target")" = 'exit 0'
rm "$target"
ln -s "$tmp/absent" "$target"
if run_install; then exit 1; fi
test ! -e "$tmp/absent"
