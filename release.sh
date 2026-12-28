#!/bin/sh
# Puts the current version of both plugins on GitHub, where other computers install them from.
#   ./release.sh OWNER/REPO        builds everything into release/
#   ./release.sh OWNER/REPO push   and publishes it. Creates the repository as a public one if it
# does not exist; an existing one must be public, too, and keeps its files. The source is never uploaded.
set -e
cd "$(dirname "$0")"
repo=$1
case $repo in ?*/?*) ;; *) echo "Usage: ./release.sh OWNER/REPO [push]" >&2; exit 1 ;; esac
v=$(sed -n 's/^  "version": "\(.*\)",$/\1/p' vscode/package.json)
grep -q "^version = \"$v\"$" goland/build.gradle.kts || { echo "goland/build.gradle.kts and vscode/package.json ($v) have different versions" >&2; exit 1; }
url=https://github.com/$repo/releases

export JAVA_HOME="${JAVA_HOME:-/Applications/GoLand.app/Contents/jbr/Contents/Home}"
sh vscode/build.sh
(cd goland && gradle -q buildPlugin "-Porg.gradle.java.installations.paths=$JAVA_HOME")

rm -rf release && mkdir release
cp "vscode/dist/fyneform-$v.vsix" release/fyneform.vsix # the same name every time, so that the link to the latest one stays
cp "goland/build/distributions/fyneform-goland-$v.zip" release/
cat > release/updatePlugins.xml <<X
<plugins>
  <plugin id="dev.fyneform.goland" url="$url/download/v$v/fyneform-goland-$v.zip" version="$v">
    <idea-version since-build="262"/>
    <name>Fyne Designer</name>
  </plugin>
</plugins>
X
sed "s|{url}|$url|g" INSTALL.md > release/INSTALL.md
# The programs contain Fyne and other libraries, whose licenses must come along.
go list -deps -f '{{with .Module}}{{if .Version}}{{.Path}} {{.Version}}	{{.Dir}}{{end}}{{end}}' ./cmd/fyneform | sort -u |
  while IFS='	' read -r name dir; do
    find "$dir" -type f \( -iname 'LICENSE*' -o -iname 'COPYING*' -o -iname 'OFL*' -o -iname 'NOTICE*' \) | sort | while read -r f; do
      printf '==== %s: %s ====\n\n' "$name" "${f#"$dir"/}"; cat "$f"; echo
    done
  done > release/LICENSES.txt
echo "Version $v is in release/"
[ "$2" = push ] || exit 0

if ! gh repo view "$repo" >/dev/null 2>&1; then # a release needs a repository with a commit
  gh repo create "$repo" --public --description "Fyne Designer: plugins for GoLand and VS Code"
  # The commit carries GitHub's no-reply address, not the private one of the account.
  set -- $(gh api user -q '"\(.login) \(.id)+\(.login)@users.noreply.github.com"')
  gh api -X PUT "repos/$repo/contents/README.md" -f message="Installation guide" -f content="$(base64 < release/INSTALL.md | tr -d '\n')" \
    -f "committer[name]=$1" -f "committer[email]=$2" -f "author[name]=$1" -f "author[email]=$2" >/dev/null
fi
gh release create "v$v" --repo "$repo" --title "Version $v" --notes-file release/INSTALL.md \
  release/fyneform.vsix "release/fyneform-goland-$v.zip" release/updatePlugins.xml release/LICENSES.txt
