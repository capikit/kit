#!/bin/sh
# Looks for personal or server data in what a change adds: the added lines of
# the diff and the commit messages between BASE and HEAD. It flags e-mail
# addresses (except noreply and example ones), home folders of a machine,
# public IPv4 addresses (documentation ranges and private ones are fine) and
# private key blocks. Well-known public resolvers (1.1.1.1, 8.8.8.8…) are fine,
# and so is what only looks like an e-mail: git@github.com:ana/shop.git, a
# SECRET-token of a test, the name of a Teams channel. The home folder may have
# the name of the module in go.mod: it is the user of its service.
# A line that must stay can carry "private-check: ignore".
set -eu
base=${1:-origin/main}
head=${2:-HEAD}
[ "$base" = all ] || git rev-parse --verify --quiet "$base^{commit}" >/dev/null || { echo "unknown revision: $base"; exit 2; }
git rev-parse --verify --quiet "$head^{commit}" >/dev/null || { echo "unknown revision: $head"; exit 2; }

# diff prints what a change adds. The first push shows every commit, so what a
# later one took out counts too.
set -- --unified=0 --no-color -- . ':(exclude)go.sum' ':(exclude)**/bun.lock' ':(exclude)**/package-lock.json'
if [ "$base" = all ]; then
	range="$head"
	diff() { git log -p --format= "$head" "$@"; }
else
	range="$base..$head"
	diff() { git diff "$base...$head" "$@"; }
fi
added=$(diff "$@" | grep -a '^+' | grep -a -v '^+++ ' | sed 's/^+//' | grep -a -v 'private-check: ignore' || true)
# Dependabot signs its commits with GitHub's support address: that exact line is fine.
messages=$(git log --format='%B' "$range" | grep -a -v -i '^co-authored-by:' |
	grep -a -v -x -F 'Signed-off-by: dependabot[bot] <support@github.com>' || true) # private-check: ignore
text=$(printf '%s\n%s\n' "$added" "$messages")

found=0
report() {
	if [ -n "$2" ]; then
		echo "$1:"
		printf '%s\n' "$2" | sed 's/^/  /' | head -20
		found=1
	fi
}

name=$(sed -n 's/^module .*\/\([a-z0-9-]*\)$/\1/p' go.mod 2>/dev/null | head -n 1 || true)

emails=$(printf '%s\n' "$text" | grep -a -o -E '[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}' |
	grep -a -v -i -E '(noreply|no-reply)@|@(([a-z0-9-]+\.)*example\.(com|org|net)|[a-z0-9-]+\.example|test\.local|localhost|users\.noreply\.github\.com)$|@[a-z0-9.-]*\.(test|invalid|local)$' |
	grep -a -v -E '^(git|SECRET-[A-Za-z]+)@|@thread\.tacv$' |
	sort -u || true)
report "E-mail addresses" "$emails"

homes=$(printf '%s\n' "$text" | grep -a -o -E '(/home/[a-z_][a-z0-9_-]*|/Users/[A-Za-z0-9_-]+|C:\\Users\\[A-Za-z0-9_-]+)' |
	grep -a -v -x -E "/home/(user|runner|app|ana|you|me|${name:-user})" | sort -u || true)
report "Folders of someone's machine" "$homes"

# The line of a drawing (d="M12 .5C5.37...") is numbers and command letters only.
ips=$(printf '%s\n' "$text" | sed -E 's/ d="[MmLlHhVvCcSsQqTtAaZz0-9eE ,.-]*"//g' | grep -a -o -E '\b([0-9]{1,3}\.){3}[0-9]{1,3}\b' | sort -u |
	grep -a -v -E '^(0|10|127|169\.254|255)\.|^172\.(1[6-9]|2[0-9]|3[01])\.|^192\.168\.|^192\.0\.2\.|^198\.51\.100\.|^203\.0\.113\.|^100\.(6[4-9]|[7-9][0-9]|1[01][0-9]|12[0-7])\.|^22[4-9]\.|^2[3-5][0-9]\.' |
	grep -a -v -x -E '1\.1\.1\.1|1\.0\.0\.1|8\.8\.8\.8|8\.8\.4\.4|9\.9\.9\.9|1\.2\.3\.4' |
	awk -F. '$1<=255 && $2<=255 && $3<=255 && $4<=255' || true)
report "Public IP addresses" "$ips"

# A header closed by a quote is a text of a test, with no key after it.
keys=$(printf '%s\n' "$text" | grep -a -E -e '-----BEGIN [A-Z ]*PRIVATE KEY-----' |
	grep -a -v -E -e '-----BEGIN [A-Z ]*PRIVATE KEY-----"' || true)
report "Private keys" "$keys"

if [ "$found" -ne 0 ]; then
	echo
	echo "Remove these, or use a placeholder (user@example.com, 203.0.113.10, /home/user)."
	echo "A line that must stay can end with a comment: private-check: ignore"
	exit 1
fi
echo "No personal or server data found in $range."
