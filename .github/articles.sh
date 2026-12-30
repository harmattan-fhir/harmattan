#!/bin/sh
# Closes a pull request that changes insights/ when its author has no agreed outline. An outline is agreed when a
# maintainer assigns its issue to the author. It reads only the names of the files, never what is in them.
# sh .github/articles.sh <pull request number> <author>
set -eu

# On its own line, so that a failed call stops the script here and closes nothing.
role=$(gh api "repos/$GH_REPO/collaborators/$2/permission" --jq .permission)
case "$role" in
  admin | write) echo "A maintainer opened it" && exit 0 ;;
esac
# A renamed file counts under its old name too.
files=$(gh api --paginate "repos/$GH_REPO/pulls/$1/files" --jq '.[] | .filename, (.previous_filename // empty)')
if ! printf '%s\n' "$files" | grep -q '^insights/'; then
  echo "No article in it"
  exit 0
fi
# An outline is an issue made with the article form, so a bug assigned to the same person does not count.
agreed=$(gh issue list --assignee "$2" --state open --limit 100 --json number,body --jq '[.[] | select(.body | contains("### What will it say?"))][0].number // empty')
if [ -n "$agreed" ]; then
  echo "Outline agreed in issue $agreed"
  exit 0
fi
gh pr close "$1" --comment "Thank you for writing for Harmattan. We agree the outline before an article is written, so this is closed for now.

Send it here: https://github.com/$GH_REPO/issues/new?template=7-article.yml. When a maintainer assigns the issue to you, they reopen this pull request too.

To correct an article, tell us what is wrong and we will fix it: https://github.com/$GH_REPO/issues/new?template=6-page.yml"
