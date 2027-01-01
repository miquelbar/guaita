#!/bin/sh
# Install the executable next to this script. No download or shell profile edits.
set -eu
umask 077
source_dir=$(CDPATH= cd -P "$(dirname "$0")" && pwd)
target_dir=${HOME:?Missing home directory}/.local/bin
target=$target_dir/guaita
if [ ! -f "$source_dir/guaita" ] || [ ! -x "$source_dir/guaita" ]; then
    echo "Extract the complete release archive before installing." >&2
    exit 1
fi
if [ -e "$target" ] || [ -L "$target" ]; then
    echo "Guaita already exists. The existing installation was left untouched." >&2
    exit 1
fi
mkdir -p "$target_dir"
stage=$(mktemp "$target_dir/.guaita.XXXXXXXX")
trap 'rm -f "$stage"' EXIT
cp "$source_dir/guaita" "$stage"
chmod 755 "$stage"
ln "$stage" "$target"
echo 'Installed. Run "$HOME/.local/bin/guaita" to start.'
