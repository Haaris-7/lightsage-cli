#!/usr/bin/env bash
# Usage: lightsage-install-bin <source> [name]
#   <source>: a local folder or file, an http(s) URL of a binary or archive
#   (.tar.gz, .tgz, .tar.xz, .tar.bz2, .zip, Homebrew bottle), or gh:<owner>/<repo>[@tag]
#   for the latest (or tagged) GitHub release asset matching this machine.
#   {os}, {arch}, {goarch}, {uarch} in a URL become linux, the Debian arch,
#   amd64/arm64 and x86_64/aarch64.
# Installs every executable it finds (in bin/ folders, else at the top) into
# LIGHTSAGE_BIN_DIR (default /opt/lightsage/bin), which is on PATH.
set -euo pipefail

src="${1:?usage: lightsage-install-bin <source> [name]}"
name="${2:-}"
dest="${LIGHTSAGE_BIN_DIR:-/opt/lightsage/bin}"
mkdir -p "$dest"

goarch="$(dpkg --print-architecture 2>/dev/null || uname -m)"
case "$goarch" in
  x86_64|amd64) goarch=amd64; uarch=x86_64 ;;
  aarch64|arm64) goarch=arm64; uarch=aarch64 ;;
  *) uarch="$goarch" ;;
esac

expand() {
  local s="$1"
  s="${s//\{os\}/linux}"
  s="${s//\{arch\}/$goarch}"
  s="${s//\{goarch\}/$goarch}"
  s="${s//\{uarch\}/$uarch}"
  printf '%s' "$s"
}

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

github_asset() {
  local spec="${1#gh:}" repo tag api
  repo="${spec%@*}"
  tag=""
  [[ "$spec" == *@* ]] && tag="${spec#*@}"
  if [[ -n "$tag" ]]; then api="https://api.github.com/repos/$repo/releases/tags/$tag"
  else api="https://api.github.com/repos/$repo/releases/latest"; fi
  curl -fsSL "$api" | jq -r --arg a "$goarch" --arg u "$uarch" '
    [.assets[].browser_download_url
      | select(test("linux"; "i"))
      | select(test($a; "i") or test($u; "i") or ($a == "amd64" and test("x64|x86-64"; "i")))
      | select(test("\\.(sha256|sig|asc|pem|sbom|json|txt|deb|rpm|apk)$"; "i") | not)
    ] | first // empty'
}

fetch() {
  local url="$1" out="$work/download"
  curl -fsSL -o "$out" "$url"
  printf '%s' "$out"
}

unpack() {
  local file="$1" into="$work/unpacked"
  mkdir -p "$into"
  case "$(file -b --mime-type "$file")" in
    application/gzip|application/x-gzip) tar -xzf "$file" -C "$into" ;;
    application/x-xz) tar -xJf "$file" -C "$into" ;;
    application/x-bzip2) tar -xjf "$file" -C "$into" ;;
    application/x-tar) tar -xf "$file" -C "$into" ;;
    application/zip) unzip -q "$file" -d "$into" ;;
    *) cp "$file" "$into/${name:-$(basename "${src%%\?*}")}"; chmod +x "$into"/* ;;
  esac
  printf '%s' "$into"
}

case "$src" in
  gh:*)
    url="$(github_asset "$src")"
    [[ -n "$url" ]] || { echo "no linux/$goarch asset in $src" >&2; exit 1; }
    root="$(unpack "$(fetch "$url")")"
    ;;
  http://*|https://*)
    root="$(unpack "$(fetch "$(expand "$src")")")"
    ;;
  *)
    [[ -e "$src" ]] || { echo "not found: $src" >&2; exit 1; }
    if [[ -d "$src" ]]; then root="$src"; else root="$(unpack "$src")"; fi
    ;;
esac

mapfile -t bins < <(find "$root" -type f -perm -u+x -path '*/bin/*' 2>/dev/null)
if [[ ${#bins[@]} -eq 0 ]]; then
  mapfile -t bins < <(find "$root" -maxdepth 2 -type f -perm -u+x 2>/dev/null)
fi
[[ ${#bins[@]} -gt 0 ]] || { echo "no executables found in $src" >&2; exit 1; }

if [[ "$root" == "$work"* ]]; then
  keep="/opt/lightsage/pkgs/$(basename "${src%%\?*}" | tr -c 'A-Za-z0-9._-' '_')"
  mkdir -p "$(dirname "$keep")"
  rm -rf "$keep"
  cp -a "$root" "$keep"
  for b in "${bins[@]}"; do
    target="$keep${b#"$root"}"
    ln -sf "$target" "$dest/$(basename "$b")"
    echo "installed $(basename "$b")"
  done
else
  for b in "${bins[@]}"; do
    ln -sf "$(realpath "$b")" "$dest/$(basename "$b")"
    echo "installed $(basename "$b")"
  done
fi
if [[ -n "$name" && ${#bins[@]} -eq 1 && "$(basename "${bins[0]}")" != "$name" ]]; then
  mv "$dest/$(basename "${bins[0]}")" "$dest/$name"
  echo "renamed to $name"
fi
