#!/bin/sh
# Install the latest dir-serve release for the current macOS/Linux architecture.
set -eu

fail() { printf 'dir-serve install: %s\n' "$*" >&2; exit 1; }

case "$(uname -s)" in
  Darwin) os=darwin ;;
  Linux) os=linux ;;
  *) fail 'Unsupported OS. On Windows, use install.ps1.' ;;
esac
case "$(uname -m)" in
  x86_64|amd64) arch=amd64 ;;
  arm64|aarch64) arch=arm64 ;;
  *) fail 'Only x64 and ARM64 are supported.' ;;
esac
# Prefer the native Apple Silicon build even in a Rosetta terminal.
if [ "$os" = darwin ] && [ "$(sysctl -n hw.optional.arm64 2>/dev/null || true)" = 1 ]; then
  arch=arm64
fi

command -v curl >/dev/null 2>&1 || fail 'curl is required.'
command -v tar >/dev/null 2>&1 || fail 'tar is required.'
if command -v sha256sum >/dev/null 2>&1; then
  checksum() { sha256sum "$1" | awk '{print $1}'; }
elif command -v shasum >/dev/null 2>&1; then
  checksum() { shasum -a 256 "$1" | awk '{print $1}'; }
else
  fail 'sha256sum or shasum is required.'
fi

version="${SWIPE_VERSION:-latest}"
base="${SWIPE_RELEASE_BASE_URL:-https://github.com/mrhuangyong/swipe-server/releases}"
case "$version" in
  latest) url="$base/latest/download" ;;
  v*) printf '%s\n' "$version" | grep -Eq '^v[0-9]+\.[0-9]+\.[0-9]+(-[A-Za-z0-9.-]+)?$' || fail 'Invalid release tag.'; url="$base/download/$version" ;;
  *) fail 'SWIPE_VERSION must be latest or a v-prefixed release tag.' ;;
esac

asset="swipe-$os-$arch.tar.gz"
dir="${SWIPE_INSTALL_DIR:-$HOME/.local/bin}"
tmp="$(mktemp -d)"
stage=
alias_tmp=
cleanup() { rm -rf "$tmp"; if [ -n "$stage" ]; then rm -f "$stage"; fi; if [ -n "$alias_tmp" ]; then rm -rf "$alias_tmp"; fi; }
trap cleanup EXIT
trap 'exit 1' HUP INT TERM
download() { curl --fail --silent --show-error --location --retry 3 --connect-timeout 15 --output "$2" "$1"; }

printf 'Downloading %s (%s) ...\n' "$asset" "$version"
download "$url/$asset" "$tmp/$asset"
download "$url/SHA256SUMS" "$tmp/SHA256SUMS"
expected="$(awk -v asset="$asset" '{name=$2; sub(/^\*/, "", name); if (name == asset) print $1}' "$tmp/SHA256SUMS")"
printf '%s\n' "$expected" | grep -Eq '^[A-Fa-f0-9]{64}$' || fail "Missing or invalid SHA-256 for $asset."
[ "$(printf '%s' "$expected" | wc -l | tr -d ' ')" = 0 ] || fail 'Duplicate checksum entries.'
actual="$(checksum "$tmp/$asset")"
[ "$(printf '%s' "$expected" | tr 'A-F' 'a-f')" = "$actual" ] || fail 'SHA-256 mismatch; installation cancelled.'
printf 'SHA-256 verified.\n'

mkdir -p "$dir"
target="$dir/dir-serve"
[ ! -d "$target" ] || fail "$target is a directory."
stage="$(mktemp "$dir/.swipe-install.XXXXXXXX")"
# Extract only the executable, never arbitrary archive paths.
tar -xOzf "$tmp/$asset" swipe > "$stage"
[ -s "$stage" ] || fail 'The package has no executable.'
chmod 755 "$stage"
installed_version="$("$stage" --version)" || fail 'The downloaded executable could not run.'
mv -f "$stage" "$target"
stage=
printf 'Installed dir-serve %s at %s\n' "$installed_version" "$target"
# Preserve the old command and native login-hook paths. Never clobber an
# unrelated executable that also happens to be named swipe.
legacy="$dir/swipe"
if [ ! -e "$legacy" ] && [ ! -L "$legacy" ] || \
   { [ -L "$legacy" ] && [ "$(readlink "$legacy")" = dir-serve ]; } || \
   { [ -f "$legacy" ] && "$legacy" --help 2>/dev/null | grep -q 'local file browser'; }; then
  alias_tmp="$(mktemp -d "$dir/.dir-serve-alias.XXXXXXXX")"
  ln -s dir-serve "$alias_tmp/swipe"
  mv -f "$alias_tmp/swipe" "$legacy"
  rmdir "$alias_tmp"
  alias_tmp=
else
  printf 'Existing unrelated swipe command left unchanged: %s\n' "$legacy" >&2
fi

# User-local install, no sudo. A piped script cannot change its parent shell.
if [ "${SWIPE_NO_PATH:-0}" != 1 ]; then
  case ":$PATH:" in
    *":$dir:"*) ;;
    *)
      if [ "$dir" = "$HOME/.local/bin" ]; then
        add_path() {
          profile="$1"
          line='export PATH="$HOME/.local/bin:$PATH" # Swipe installer'
          if ! grep -Fqx "$line" "$profile" 2>/dev/null; then
            printf '\n%s\n' "$line" >> "$profile" || return 1
          fi
        }
        shell="${SHELL:-}"
        case "${shell##*/}" in
          zsh) add_path "${ZDOTDIR:-$HOME}/.zshrc" || printf 'Could not update .zshrc.\n' >&2 ;;
          bash)
            add_path "$HOME/.bashrc" || printf 'Could not update .bashrc.\n' >&2
            if [ -f "$HOME/.bash_profile" ]; then login="$HOME/.bash_profile"
            elif [ -f "$HOME/.bash_login" ]; then login="$HOME/.bash_login"
            else login="$HOME/.profile"; fi
            add_path "$login" || printf 'Could not update login profile.\n' >&2
            ;;
          *) printf 'Add %s to your shell PATH if needed.\n' "$dir" ;;
        esac
      fi
      printf 'Open a new terminal, or add %s to PATH in the current terminal.\n' "$dir"
      ;;
  esac
fi
printf 'Run dir-serve --help to get started. Use dir-serve upgrade or update to upgrade.\n'
