# The Scorewriter Acid Test scores

Nine scores, each combining hard but legitimate notation in one file:
nested tuplets, additive meters, a voice moving between the staves of a
piano, quarter tones, lyrics with elisions, chord symbols with altered
degrees, part groups, repeats and jumps. The W3C suite beside this folder
tests one feature per file; these test the features meeting each other.

`acid_test.go` checks that each one survives being read by gscore and
written back out, using the same comparison as the acid test's own
round-trip score: both files are reduced to facts — pitch, onset and
duration, ties, tuplets, marks, directions, lyrics, chord symbols,
metadata, and the presentation hints (accidentals, beams, breaks) — and
every fact of the source has to be in the export.

## Where they came from

The `tests/` folder of the Scorewriter Acid Test, one `score.musicxml` per
test, renamed for the test's id:

    for d in tests/*/*/; do
        cp "$d/score.musicxml" "$(basename "$d" | sed -E 's/^([a-z]+-[0-9]+).*/\1/').musicxml"
    done

Every score is dedicated to the public domain under CC0 1.0, as its
`<rights>` says. When the acid test's scores change, copy them again and run
`go test ./internal/format/musicxml -run Acid`.
