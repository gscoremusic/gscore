#!/bin/sh
# Refresh the Scorewriter Acid Test snapshot the web site publishes.
#
#     sh web/acid/update.sh [path/to/scorewriter-acid-test]
#
# The test is a project of its own, with its own repository
# (default: ../scorewriter-acid-test beside this one, or $ACID_SRC), and
# the site is built where that repository is not, so what the site shows is
# kept here, committed:
#
#     report.html                 the results page, pictures and all
#     scorewriter-acid-test.zip   the tests, the tool, the grades and
#                                 BUILDING.md, for anyone to run it
#
# This takes the renderings already in the test's build/ and does not run
# any application. To publish new renderings of gscore, first run, in the
# test's folder:
#
#     make gscore-src GSCORE_SRC=/path/to/this/repository
#
# and grade them (make grade-gscore) if they changed.
#
# (C) Copyright 2026 Sebastien Tricaud. MIT licence; see LICENSE.

set -eu

here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$here/../.." && pwd)
acid=${1:-${ACID_SRC:-"$root/../scorewriter-acid-test"}}

if [ ! -f "$acid/acid/__main__.py" ]; then
    echo "no Scorewriter Acid Test at $acid" >&2
    echo "usage: sh web/acid/update.sh path/to/scorewriter-acid-test" >&2
    exit 1
fi
acid=$(cd "$acid" && pwd)

# The tool is a Python package and must run from the test's top folder.
cd "$acid"
python3 -m acid report --html "$here/report.html"
python3 -m acid dist --out "$here/scorewriter-acid-test.zip"
echo "updated $here (commit report.html and scorewriter-acid-test.zip)"
