# The user manual

Everything Gscore does, in order, for when you want the detail rather than the tour.

If you have not written anything yet, start with
<span class="menu-path">Help → Write your first score…</span>, which walks you
through four bars for piano inside the program itself, or with the
[quick start](quickstart.md) — it is twenty minutes and it covers the eighty
per cent. This chapter is the other twenty, and it is meant to be dipped into
rather than read straight through. Musical words are explained in the
[index of musical terms](glossary.md).

**In this chapter**

- **Finding your way:** [the window](#the-window) ·
  [the ideas it is built on](#the-ideas-it-is-built-on)
- **Writing:** [writing music](#writing-music) · [marks](#marks) ·
  [words, chord symbols, rehearsal marks](#words-chord-symbols-rehearsal-marks) ·
  [lyrics](#lyrics) · [symbols](#symbols-nobodys-font-has) ·
  [drawing](#drawing-on-the-score)
- **Instruments:** [staves and parts](#staves-and-parts) ·
  [guitar, tab and drums](#guitar-tab-and-drums) · [playing](#playing)
- **The page:** [how the page is laid out](#how-the-page-is-laid-out) ·
  [what the score remembers](#what-the-score-remembers-about-how-you-were-reading-it) ·
  [reading aids](#reading-aids) · [templates](#templates) · [fonts](#fonts)
- **Files:** [import and export](#import-and-export) ·
  [several movements](#a-work-in-several-movements) ·
  [work that was not saved](#work-that-was-not-saved)
- **Further:** [analysis](#analysis) · [scripting](#scripting) ·
  [settings and the keyboard](#settings-and-the-keyboard) ·
  [the whole keyboard](#the-whole-keyboard)

## The window

<figure class="shot">
<img src="images/manual-window.png" alt="The Gscore window with a flute and
piano score open, six numbered markers on it: 1 on the menu bar, 2 on the
toolbox down the left, 3 on the music, 4 on the small round button beside the
flute staff's name, 5 on the inspector down the right, 6 by the play and stop
buttons and the clock.">
<figcaption><b>The window.</b> The numbers are the list below.</figcaption>
</figure>

<ol class="steps">
<li><b>Top — the menus.</b></li>
<li><b>Left — the toolbox.</b> What you are about to write, and a zoom slider.</li>
<li><b>Middle — the music.</b></li>
<li><b>Down the music's left edge</b>, a button for each staff that jumps to
the end of that staff. (The score itself opens at the beginning, the way a
document does; the buttons are for somebody who opened it to <i>add</i> to
it.)</li>
<li><b>Right — the inspector.</b> What this score is, which tune of a book you
are looking at, the staves, and the fingering for the note you are on.</li>
<li><b>Top right — a play button and a clock.</b></li>
</ol>

Drum staves get a set of input pads, because a drum staff's lines name
instruments rather than pitches and there is nothing on the page to tell you
that the top space is a hi-hat.

## The ideas it is built on

**A score has parts; a part has measures; a measure has voices; a voice has
elements.** An element is a note, a chord or a rest. Two independent lines
written on one staff are two *voices*, and they are written across each other
rather than after each other. The **Voices** section of the toolbox, or
<kbd>Alt</kbd>+<kbd>1</kbd> to <kbd>Alt</kbd>+<kbd>4</kbd>, picks which line
you are writing — see [two voices on one staff](voices.md).

**A pitch is a step, an octave and an alteration** — not a position on a
staff. That is why transposing keeps your spelling, and why what *sounds* can
differ from what is *printed*.

<figure class="music">
<img src="images/manual-model.svg" width="760" height="372" alt="Nested boxes. A score holds parts, Flute and Piano; a part holds measures, one after another; a measure holds voices, Voice 1 and Voice 2; a voice holds elements, each a note, a chord or a rest. Underneath: a step, E, plus an octave, 4, plus an alteration, flat, make the pitch E flat 4.">
<figcaption><b>What a score is made of</b>, from the outside in, and what a pitch is made of.</figcaption>
</figure>

**The engraving holds no geometry.** Laying out a page is a pure function from
music to shapes, measured in staff spaces rather than pixels. That is what
lets the same engine serve the screen, the printer and the PDF without any of
them disagreeing.

**Strip or pages.** Gscore opens as a continuous strip — one unbroken line of
music — because that is the shape writing wants.
<span class="menu-path">View → Paginated</span> shows pages. Printing always
paginates whatever the screen is doing.

**Concert pitch is a view, not a change.** A clarinet in B flat reads a C and
a B flat comes out. <span class="menu-path">View → Concert pitch</span> shows
every part as it *sounds*; what is stored is untouched, and writing on a
transposing staff still goes in as what its player reads.

## Writing music

There are four ways in. They write the same music and you will use all four.

### With the mouse

<kbd>i</kbd> turns the pointer into a pen; <kbd>i</kbd> again turns it back.
In the menus it is **Insert ▸ Write with the mouse**, which reads **Write with
the keyboard** while the pen is on and takes you back.
<kbd>Shift</kbd> flips whichever mode you are in for as long as you hold it,
so picking something up while writing — or writing one note while editing —
does not cost a mode change.

### With the keyboard

Choose a length, choose a pitch, press <kbd>Space</kbd>.

| Key | Length |
|---|---|
| <kbd>1</kbd> | whole |
| <kbd>2</kbd> | half |
| <kbd>3</kbd> | dotted half |
| <kbd>4</kbd> | quarter |
| <kbd>5</kbd> | dotted quarter |
| <kbd>8</kbd> | eighth |
| <kbd>9</kbd> | sixteenth |
| <kbd>0</kbd> | thirty-second |
| <kbd>.</kbd> | dot what is selected — again for two dots, three, then none |

<figure class="music">
<img src="images/manual-lengths.png" width="678" height="161" alt="Eight notes in a row, from a whole note down to a thirty-second, with the key that writes each under it: 1, 2, 3, 4, 5, 8, 9, 0.">
<figcaption><b>The lengths on the keys.</b> The digits run from long to short, with the dotted ones in between.</figcaption>
</figure>

<kbd>↑</kbd> and <kbd>↓</kbd> move the pitch a step; with <kbd>Shift</kbd>, an
octave. <kbd>Enter</kbd> writes a rest of the current length.
<kbd>Ctrl</kbd>/<kbd>⌘</kbd>+<kbd>Space</kbd> adds another notehead to the note
just written, which is how chords are built.

Accidentals: <kbd>+</kbd> sharpens (again for a double sharp, again for none),
<kbd>-</kbd> flattens the same way. <kbd>#</kbd>, <kbd>_</kbd> and <kbd>=</kbd>
set sharp, flat and natural outright — and <kbd>=</kbd> with nothing selected
ties instead, because that is what the key is free for.

The **half sharp** and the **half flat** — a quarter tone up or down, drawn as
a sharp with one stroke and a flat turned round — are in the toolbox's
Accidentals and in <span class="menu-path">Edit → Accidental</span>. They
hold to the barline as any sign does, they are played a quarter tone off the
note, through the soundfont and without one, and they are kept in the
`.gscore` file and in MusicXML.

A sign is printed where it tells the reader something they do not already
know, and nowhere else. An accidental holds to the end of its bar, so a note
written on a line something has already altered takes that alteration: write
a B flat and the next B in the bar is a B flat too, with nothing in front of
it. Ask for a natural and you get a natural — once, on the note that needs
it, not again on the two after it. A reminder you want anyway is what the
brackets are for.

<figure class="music">
<img src="images/manual-accidentals.png" width="407" height="164" alt="Two bars. In the first, a B with a flat in front of it, a B with no sign, a B with a natural in front of it and a B with no sign; under them B flat, B flat, B natural, B natural. In the second bar a whole-note B with no sign.">
<figcaption><b>A sign holds to the barline.</b> The second B is still flat and the fourth is still natural, with nothing printed in front of either. The barline clears them all.</figcaption>
</figure>

### By typing

<kbd>Ctrl</kbd>/<kbd>⌘</kbd>+<kbd>K</kbd> opens the typing bar. A note is two
facts, how long and which pitch, in the order a musician says them.

| Written | Means |
|---|---|
| `8abcdef` | six eighth notes, climbing |
| `4cde 8fg` | quarters c d e, then eighths f g |
| `4.c` | dotted — as many dots as you write |
| `c4` | middle C; the octave is scientific |
| `f#3` | F sharp (`s` works for the sharp too) |
| `a_` | A flat, *inside a run* |
| `bb4` | B flat, where the note stands on its own |
| `fn` | F natural, whatever the signature says |
| `[ceg]` | a chord, read from the bottom up |
| `+3` / `−2` | a third above / a step below the note before |
| `r` | a rest |
| `\|` | the next bar, making one if the music has run out |
| `tie`, `slur`, … | a mark on everything after it; the same word again turns it off |
| `transpose-up` | a word that is not music runs the command of that name |

A length stays in force until you give another. Inside a run it needs a space
in front of it, because digits straight after a note are its octave. In a run
`b` is the note B — it has to be, or `8abcdef` would start on an A flat — so a
flat inside a run is `_`; a note standing alone still takes `bb4`, because
that is how everybody writes B flat.

<figure class="music">
<img src="images/manual-typing.png" width="301" height="172" alt="One bar: two quarter notes, C and E, then four eighth notes beamed together, F G A B. Under them what was typed: 4c e 8f g a b.">
<figcaption><b><code>4ce 8fgab</code></b>, as it comes out. The <code>4</code> holds for the <code>e</code>; the <code>8</code> holds to the end.</figcaption>
</figure>

A line is read whole before anything is written, so a line with a mistake in
it writes nothing, says what was wrong, and leaves your line in the box to
fix. Everything one line writes is one undo.

<span class="menu-path">Help → How to type music</span> is the full reference,
generated from the parser, so it cannot go stale.

<figure class="shot">
<img src="images/dialog-typing.png" alt="The How to type music window,
listing what can be typed for lengths, pitches, chords and marks, each with an
example.">
<figcaption><b>Help → How to type music.</b> Everything the typing bar
understands, on one page.</figcaption>
</figure>

### By script

<span class="menu-path">Insert → Script console…</span>. See
[Scripting](#scripting) below.

### Bars

Fill a bar and Gscore starts the next one. <kbd>Tab</kbd> ends one early.
<kbd>m</kbd> adds a bar at the end;
<span class="menu-path">Insert → Measures after this one…</span> adds several.

<span class="menu-path">Bar → Keep bars to the meter</span> decides what
happens when a note will not fit. On — the default — the overflow moves into
the next bar and the arithmetic stays right, which is what makes typing music
in feel like typing. Off, bars may be any length, which plenty of old music
barred by phrase needs and no amount of correction will fix. A score whose
staves are in different meters is the exception: its bars are always kept to
their meters, on or off — see **Staves in different meters** under [Staves and parts](#staves-and-parts).

<figure class="music">
<div class="pair">
<div><b>On</b><img src="images/manual-meter-on.png" width="360" height="106" alt="Two bars of four-four. The first has three quarter notes, C D E, and is short; the half note F begins the second bar, followed by G and A."></div>
<div><b>Off</b><img src="images/manual-meter-off.png" width="276" height="106" alt="One bar of four-four holding five beats: C D E as quarters and a half note F."></div>
</div>
<figcaption><b>C D E, then a half note F, with three beats gone.</b> Kept to the meter, the F does not fit, so it goes into the next bar whole, never cut in two and tied behind your back. Not kept to it, the bar takes all five beats.</figcaption>
</figure>

A rest — or a note — can be made invisible: select it and choose
<span class="menu-path">Edit → Invisible</span>. It keeps its room and its
time, so the bar still adds up, but prints nothing: the page shows what the
original showed, which is often empty space where the arithmetic wants a
rest — a second voice that falls silent, a bar that opens on an upbeat. An
invisible note is not played either: it takes its time in silence. The
editor draws it grey so it can be found and picked up again; the PDF and the
exports show nothing. The same entry makes it visible again.

A bar you are part-way through keeps the room the rest of it will take, so
there is somewhere to put the cursor. There is always one empty bar drawn past
the end of the music, so there is somewhere to click to carry on; it becomes
real when you write in it, and a score does not pick up a stray empty bar just
for having been looked at. Neither happens on a printed page, where a short
bar is short on purpose.

A meter with half a beat over, such as **4½ over 4** (four quarters and an
eighth), is typed in <span class="menu-path">Insert → Time signature from
here…</span> → **Type a meter…** as `4^1/2/4`, `4½/4` or `4.5/4`. It is
printed with the ½ beside the 4 and the bar counted in quarters. A quarter,
three quarters, a third and two thirds of a beat work the same way (`7^1/4/8`,
`3^2/3/4`); those are the fractions music fonts have signs for.

<span class="menu-path">Score → Pickup measure…</span> sets an anacrusis: the
bar is left short and bar *one* becomes the first full bar, so the numbering
matches a published edition.

#### Picking bars up

The band that appears above a bar when you move over it picks the whole bar
up, every voice of it. **Shift-click another band** and every bar between the
two comes with it, however far apart they are and across as many systems as it
takes. **⌘-click a bar** (Ctrl-click on Windows and Linux), on its band or on
the music itself, and that one bar joins the selection without the bars
between; ⌘-click it again to put it down. The bar the cursor is standing in
counts as picked up, so you can start from wherever you are. Bars on the
staff below can be added the same way, which is how both hands of a piano
passage are picked up together. Then <kbd>⌘C</kbd> copies the passage,
<kbd>⌘X</kbd> cuts it and <kbd>Backspace</kbd> empties it. Bars picked up one
at a time paste back as neighbours, bars 1, 3 and 5 landing as three bars in
a row, and bars from two staves paste back onto two staves, the lower one
under wherever you paste.

Music picked up with a barline in it keeps the barline. Paste it anywhere and
it goes back down as bars: the first bar of the copy into the bar you are on,
the second into the next, and so on, each taking the place of what was there.
That holds for notes picked up across a barline too — half of one bar and half
of the next land as half of one bar and half of the next, not as a heap in
one. A run inside a single bar is a run of notes and still lands as one.

Music picked up from **two voices** keeps them apart in the same way: each
line of the copy goes back to a line of its own, so a bar of a piano part
pastes as the bar it was rather than as both hands in the upper voice. A copy
of one line still goes wherever the pen is, which is how a phrase is moved
from one voice to the other.

### Tuplets

<kbd>Ctrl</kbd>/<kbd>⌘</kbd> plus <kbd>2</kbd>–<kbd>9</kbd> makes a duplet
through a nonuplet; on a selection, those notes become the group.
<kbd>Ctrl</kbd>+<kbd>1</kbd> takes the group back to one note.
<span class="menu-path">Insert → Tuplet → Other number…</span> for anything
stranger. A group that is beamed together gets no bracket, which is the rule
in Gould and in every published score.

<figure class="music">
<img src="images/manual-tuplets.png" width="347" height="122" alt="Three triplets in a bar. Two groups of three eighth notes, each beamed, with only a 3 by the beam; then three quarter notes with a bracket and a 3 under them.">
<figcaption><b>Beamed, a triplet needs only its number;</b> the beam already says which notes are in it. Quarters have no beam, so they get the bracket.</figcaption>
</figure>

A run that ran over the barline while you were writing it comes home when
you make it a group. Three eighths take a beat and a half and a triplet of
them takes one, so the third note — which had nowhere to go but the next bar
— fits in the bar you wrote it in as soon as you say what it is. Select all
three across the barline and ask for the triplet. A group that still would
not fit is refused rather than shuffled about.

### Words on a note

<span class="menu-path">Insert → Text…</span> writes words beside the note
that is selected. The *kind* — expression, technique, tempo, direction,
plain — decides how they are set and where they go, so every "rit." in the
score comes out alike and they change together. **Where** overrules that for
one mark where the music wants it: over the staff or under, whatever its
kind usually does.

Click the words to pick them up: Enter opens them for changing, with what
they say already in the box, and Backspace takes them off. A note that
carries two keeps the other one.

### Printing

<span class="menu-path">File → Print</span> lays the score out on the paper
<span class="menu-path">File → Page setup</span> says it is printed on,
chooses the type size the way the PDF does, and gives each page of the
engraving a sheet of its own — so a staff is never cut in half by the edge
of the paper, and what comes out of the printer is what comes out of
<span class="menu-path">File → Export → PDF</span>. Gilbert goes in the
corner of the first sheet, as he does in the PDF, and on no other.

## Marks

Most have a single key. All are in <span class="menu-path">Edit</span> or
<span class="menu-path">Insert</span>.

| Mark | Key |
|---|---|
| Tie | <kbd>t</kbd> or <kbd>/</kbd> |
| Slur | <kbd>s</kbd> or <kbd>;</kbd> |
| Beam together, or break the beam | <kbd>b</kbd> |
| Stem up / down | <kbd>u</kbd> / <kbd>d</kbd> |
| A tie above / below — click the tie first | <kbd>u</kbd> / <kbd>d</kbd> |
| Accent | <kbd>!</kbd> |
| Marcato | <kbd>^</kbd> |
| Staccato | <kbd>,</kbd> |
| Staccatissimo | <kbd>'</kbd> |
| Tenuto | <kbd>:</kbd> |
| Crescendo / diminuendo over the selection | <kbd>&lt;</kbd> / <kbd>&gt;</kbd> |
| Repeat the bar before | <kbd>r</kbd> |
| A word over the music | <kbd>Shift</kbd>+<kbd>T</kbd> |
| Chord symbol | <kbd>c</kbd> |
| Lyrics | <kbd>l</kbd> |

<figure class="music">
<img src="images/manual-marks.png" width="713" height="141" alt="Four bars showing a tie, a slur, an accent, a marcato, a staccato, a staccatissimo, a tenuto, a crescendo hairpin and a diminuendo hairpin, each with the key that writes it printed above it: T, S, !, ^, comma, apostrophe, colon, less-than, greater-than.">
<figcaption><b>The marks with a key of their own</b>, and the key over each.</figcaption>
</figure>

**A beam over a rest.** Left alone, a beam stops at a rest. To carry it over
one, select the rest together with the notes round it and press
<kbd>b</kbd>: the beam runs over the rest and a short stem comes from it
towards the rest, stopping just before it. The rest can be the first or the
last thing under the beam as well as in the middle of it. It has to be one
that could have a beam, an eighth rest or shorter; a longer rest breaks the
beam whatever is selected. <span class="menu-path">Edit → Beam →
Automatic</span> on the same selection takes it back.

Also on the menus: dynamics from `pppp` to `fff`; octave lines (8va, 8vb,
15ma, 15mb); tremolos of one to four slashes, two-note tremolos, and an
unmeasured buzz roll; first- and second-time repeat endings; barlines single,
double, final and repeat.

**A dynamic written by hand.** <span class="menu-path">Insert → Dynamic →
Written by hand…</span> takes a marking the menu does not have, `mp-f` or
`più f` or `p subito`, and sets it in the same font as the others: the
letters p, m, f, r, s, z and n come out as dynamic glyphs and any other word
in italics beside them. A player cannot read `mp-f`, so the dialog asks how
loud it is played and offers the last marking it finds in the words. Click
the marking to see what it plays as; double-click it to change it, which
works on the standard dynamics too.

**Slash notation.** Rhythm with no pitch, for a player to fill with chords of
their own. <span class="menu-path">Bar → Fill with slashes</span> writes a
stemless slash on every beat of the bars picked up — four in 4/4, two dotted
ones in 6/8 — replacing what was in the voice the cursor is on, and keeping
its chord symbols, each on the slash of its beat: a chart's "comp here".
<span class="menu-path">Bar → Rhythmic slashes</span> turns the notes picked
up into slashes that keep their stems, beams, ties and dots — "this rhythm,
your voicing" — and turns them back into the notes they were when you use it
again. Slashes sit on the middle line whatever note they were written as, and
are not played. They come in from MusicXML, MuseScore and Finale files and go
out to MusicXML the same way.

<figure class="music">
<img src="images/manual-slashes.png" width="405" height="138" alt="Two bars. The first has four stemless slashes on the middle line with the chords C and A minor over them; the second has slashes with stems, a dotted quarter, an eighth and a half, under the chords F and G7.">
<figcaption><b>Fill with slashes</b>, in the first bar: a slash a beat, the chords kept. <b>Rhythmic slashes</b>, in the second: this rhythm, your voicing.</figcaption>
</figure>

**Noteheads.** <span class="menu-path">Edit → Notehead</span> draws the notes
picked up — or the one notehead of a chord you clicked — with another shape:
a cross, a circled cross, a plus, a circle round the notehead, a square, a
triangle either way up, a diamond, a notehead struck through either way, an
arrow up or down for the highest or lowest note an instrument has, or a slash.
<span class="menu-path">Normal</span> puts the ordinary one back.
<span class="menu-path">Edit → Notehead → In brackets</span> puts the notehead
in brackets, for a note that may be left out or is heard and not played, and
takes them off again; the accidental goes outside the brackets and the dots
after them. Shapes and brackets come in from and go out to MusicXML, and come
in from MuseScore.
<span class="menu-path">Edit → Notehead → In one pair of brackets</span> puts
one pair round all the notes picked up, for a passage that may be left out:
the opening bracket in front of the first note, with its accidental inside,
and the closing one after the last. Asked again it takes the pair off. These
are kept in a .gscore and are not written to MusicXML.

<figure class="music">
<img src="images/manual-noteheads.png" width="879" height="368" alt="Thirteen notes on the middle line, each with a different notehead and its name under it: cross, circled cross, plus, circled, square, triangle, triangle down, diamond, struck, back struck, arrow up, arrow down, slash.">
<figcaption><b>Edit → Notehead</b>, every shape on the menu.</figcaption>
</figure>

**Repeats.** <span class="menu-path">Insert → Repeat → Open a repeat before
this bar</span> and <span class="menu-path">Close a repeat after this
bar</span> put the signs on the barlines either side of the bar picked up. On
the first bar the open repeat goes after the clef, key and meter, since
there is no barline in front of it; click it to take it away. A close
repeat with no open repeat before it goes back to the beginning either way.
Where a line ends at an open repeat, the sign is printed at the head of the
next line, after the clef and key, and the line above ends on a plain
barline — or on the close repeat, where one repeat ends as the next begins.

**Endings for any times through.** <span class="menu-path">Insert → Repeat →
First time</span>, <span class="menu-path">Second time</span> and the rest put
a bracket over the bars picked up, or over the bars a run of notes lies in.
<span class="menu-path">Ending for the times…</span> asks which times through
the bracket is played — type 1, 3, 5 for the odd times and give the next
bracket 2, 4. Click a bracket and press <kbd>Enter</kbd> to change its
numbers, or <kbd>Backspace</kbd> to take it away.

<figure class="music">
<img src="images/manual-endings.png" width="494" height="133" alt="A repeated passage. The first bar is played every time; over the second, a bracket marked 1, 3, 5 ends in a repeat sign; over the third, a bracket marked 2, 4.">
<figcaption><b>1, 3, 5 and 2, 4.</b> The odd times through take the first bracket and go back; the even ones take the second.</figcaption>
</figure>

**Copying a repeat sign.** A bar drawn as the one- or two-bar repeat sign has
no notes on the page, so a click on it picks up the bar. Copy it and paste it
on another bar and that bar becomes the same sign. A bar of music pasted whole
over a sign takes its place. A two-bar sign is not pasted where there are not
two bars before it.

<p class="tip"><b>Turning a tie over.</b> A tie goes on the side away from the
stems, which is right nearly always. Click the curve itself and press
<kbd>u</kbd> or <kbd>d</kbd> to say otherwise, or
<span class="menu-path">Edit → Stem → Automatic</span> to hand it back to the
engraver. On a chord it is one curve at a time: the notehead you clicked turns
and the others stay. Where you put it is saved with the score.</p>

<p class="tip"><b>A tie carries its accidental.</b> A note tied from an
altered one is that note still sounding, so it is played altered even where
nothing is printed in front of it: a B flat tied over the barline to a plain
B is heard as B flat for both. If the note after the tie has a sign of its
own — a natural, say — it is a new note and is struck.</p>

Everything written outside the staff is placed against an outline of what is
already there, working outwards in the order engraving puts them in — trills
and ornaments nearest, then bar numbers, then dynamics and hairpins on one
line, then octave lines, directions, volta brackets, and furthest out the
rehearsal letters and the tempo. That is why marks do not collide, and why a
row of dynamics stays on one line instead of stepping down the page.

### Words, chord symbols, rehearsal marks

**Text** (<kbd>Shift</kbd>+<kbd>T</kbd>) asks what *kind* of writing it is, and the kind
decides how it is set and where it goes — so every "rit." in a score comes out
identical without you formatting anything.

**Chord symbols** (<kbd>c</kbd>) show you what Gscore made of what you typed
before you commit, which is the only way to find out what it thinks `C7#9` is
without writing it in first. You can have the name, a fretboard diagram, or
both. A second chord in brackets after the first, `Gm7[Eb7/Ab]`, is set as a
chord of its own, full size and in brackets; it is played as the first.

**Rehearsal marks** are stored as a place in a sequence rather than as a
letter, so inserting one in the middle renumbers the rest. On a large score
the mark is repeated over the top staff of each bracketed family, because a
cellist at the foot of a twenty-stave page cannot read a letter eighteen
staves up.

### Lyrics

<span class="menu-path">Staff → Lyrics…</span> (<kbd>l</kbd>) takes the whole
verse as one block of text rather than syllable by syllable. You type it as
you would write it and it is handed out to the notes in order, one syllable
each. Rests are passed over, and a tied pair is one sound and takes one
syllable.

<figure class="shot">
<img src="images/lyrics-folks.png" alt="Four bars of melody. Under them the
words &ldquo;Folks in dusk-y &lsquo;Hah-lum&rsquo;, Nev-er sad nor
sol-emn,&rdquo;, one syllable to a note, with a hyphen between the halves of
each broken word.">
<figcaption><b>One line of text, twelve notes.</b> Typed as
<code>Folks in dusk-y "Hah-lum", Nev-er sad nor sol-emn,</code> — the hyphens
are the only thing you have to think about, and the quotes and the comma ride
along with the syllables they belong to.</figcaption>
</figure>

Count the syllables against the notes and you have the whole of the rule:
`Folks`, `in`, `dusk-`, `y` fill the first bar, and `"Hah-` and `lum",` are the
two notes of the second. Three pieces of punctuation do the work:

| | |
|---|---|
| `-` | breaks a word across notes — `dusk-y` |
| `_` | holds a syllable — see below |
| `<>`, `<4>` | leave bars alone — see below |

Reopening the dialog brings the verse back **as you typed it**, so you correct
a verse rather than writing it again. Set the verse number to 2 and type again
for a second verse; it stacks underneath. Applying replaces that verse
outright, so you never find the tail of a longer version left behind — on the
whole staff, not only on the notes a syllable can land on.

#### Holding a syllable

Write `_` onto the end of a word and the word is held where it already is,
with the long line that tells the singer to stay on it. The line runs for as
long as the sound does — over a tie, and over the barline the tie crosses —
and stops where the note stops:

```
Dance at night and sleep a-way the days;_ Here's their new cre-a-tion,
```

<figure class="shot">
<img src="images/lyrics-held.png" alt="Four bars. The word &ldquo;days;&rdquo;
sits under a whole note tied across the barline into a dotted half, and a long
line runs from the word across the tied note, stopping before the rest that
follows.">
<figcaption><b><code>days;_</code>.</b> One syllable on one note, held: the
line runs from the word to the end of the sound and no further.</figcaption>
</figure>

A `_` standing **on its own** is the other thing. It takes a note of its own —
one with no word on it — and carries the syllable before it over that note as
well. That is a melisma, one syllable sung across several separate notes, and
the lone `_` is how you say which ones: `A-men_ _ _` is three notes on `men`.

#### Bars nobody sings in

Most of the time you need nothing for this. The words begin at the first note
there is to sing, so if the voice **rests** through an introduction the verse
already starts in the right bar, and a bar of rests in the middle is passed
over without being asked.

The markers are for the other case: bars that *have* notes on this staff and
should carry no words — a staff that doubles an instrumental line, a refrain
somebody else sings, a second verse that comes in later than the first. `<>`
is one such bar and `<4>` is four:

```
<4> Folks in dusk-y "Hah-lum", <8> Nev-er sad nor sol-emn,
```

A marker counts exactly the bars it says, and the words start again at the top
of the bar after them. It is punctuation rather than a word, so `<4>Folks` and
`<4> Folks` are the same thing, and anything between angle brackets that is not
a number is just words.

Two things worth knowing. Bar by bar, the words go under the **first voice
that has notes in it** — so a staff whose music is written in its second
voice, with the first left empty, is sung all the same. And a verse is one
block for the whole staff: there is no "lyrics from here", which is what the
markers are instead. Opening the dialog puts the caret at the end of what is
already there, so pressing <kbd>l</kbd> and typing carries the verse on. Give
more syllables than there are notes and Gscore writes as many as fit and tells
you how many it could not.

### Symbols nobody's font has

<span class="menu-path">Insert → Symbol → Draw a new one…</span> is a pixel
editor with the staff lines showing, so you can see where your mark will sit.
Place the result on a note like any other articulation. It travels inside a
`.gscore` file attached to its note, so it is still a musical mark when it
arrives somewhere else rather than a floating picture.

<span class="menu-path">Insert → Symbol → Use a picture…</span> is the other
door, for a device or a logo that was never a drawing: the picture is used as
it is — an SVG keeps its outlines, a photograph keeps its colours — and how
large it prints is settled by dragging a corner afterwards.

<span class="menu-path">Insert → Symbol → From the clipboard</span> is that
again without the trip through a file. Copy a picture anywhere, and it goes
straight in at the cursor. It is not named: a picture pasted in is one you are
placing rather than filing, so Gscore gives it a UUID and you pick it out of
the palette by its picture. Where the window cannot read the clipboard by
itself it asks you to press <kbd>⌘V</kbd>, and takes that paste instead.

Click a symbol on the page to pick it up: the arrow keys move it and the
corner handles resize it. While it is picked up Gscore draws **guides** — a
dashed box round every other symbol that is the same size as it, and a dashed
line wherever it lines up with one, by their tops, their bottoms, their
middles or their edges. The status line says the same thing in words. Nothing
snaps and nothing moves on its own: the guides tell you what is true, and the
keys are what change it.

Symbols can be imported from another `.gscore` and shared as one. Whatever is
in your symbols folder is available to every score.

<p class="tip"><b>A symbol and a bar number want the same paper.</b> Both go
above the staff at the head of the bar, so a diagram over bar 13 has the
numeral 13 printed through it. <span class="menu-path">Score → Bar
numbering…</span> has <b>Not over a bar with a symbol on it</b> for scores
where the symbol is what the reader is looking at. It is off by default,
because in a score being rehearsed the number is the thing.</p>

### Drawing on the score

Pencil on a part: a circle round the passage that keeps going wrong, an arrow
to where the eye goes next, shading over the bars that belong together, and
the **glasses** over the bar where everybody has to look up. The glasses are
also in the symbol palette, in every score, without anybody drawing them.

The **Draw** section of the panel on the right, under the staves,
starts folded; click its title to open it, and it stays the way you leave it.
Pick a tool to start drawing; pick it again, or press <kbd>Esc</kbd>, to
stop. <span class="menu-path">Insert → Draw on the
score…</span> does the same.

- **Shapes:** freehand, line, joined lines (click each corner, double-click to
  finish), arrow, arc (drag its ends, then move to bend it and click),
  rectangle, ellipse and wedge.
- **Line:** thin or thick; whole, dashed, dotted or wavy, or none at all
  for a shape that is only its fill; an arrowhead at either end; any colour.
- **Along the line:** even, growing, fading or swelling. A whole line is
  drawn as a pen stroke, narrow at the point and wide where it grows — the
  thick tapered curve over a phrase. A wavy line swings wider and with longer
  waves as it grows: the vibrato that opens out, the trill that dies away.
- **Fill** (rectangles, ellipses and wedges — a filled wedge is a solid
  triangle): a colour, lines, crossed lines or dots,
  in a colour of its own, and as see-through as you like. A fill is drawn
  under the notes, so a see-through one works as a highlighter.
- **Words** (the **T**): click where they begin and type, on the page, in
  the size and face they will have; <kbd>Return</kbd> starts a new line.
  Click anywhere else, or press <kbd>⌘</kbd> and <kbd>Return</kbd>, to keep
  them; <kbd>Esc</kbd> gives them up. Under **Words** in the panel are the
  font (serif, sans or mono), the size, bold, italic, and whether the lines
  are ranged left, centred or ranged right; the line's colour is theirs too.
  Those can be chosen before typing, while typing, or for words picked up
  afterwards. Click words with the **T** in hand to change what they say;
  emptied, they are taken away. A rectangle drawn round them and an arrow
  from it make a boxed note to the players.
- The **pointer**, first in the row, draws nothing: click a drawing with it
  to pick the drawing up. With the pencil put away, clicking a drawing's line
  picks it up too (a click on a note still picks up the note). While a
  drawing is picked up the panel shows how it is drawn, and changing the
  panel changes the drawing: fill it, colour it, make it see-through, thicken
  it, put an arrowhead on it. The arrow keys move it a quarter of a staff
  space at a time, a whole space with <kbd>Shift</kbd>; however many presses
  it takes, <kbd>⌘Z</kbd> puts it back in one. <kbd>Delete</kbd> or
  <kbd>Backspace</kbd> takes it away, <kbd>Esc</kbd> puts it down. A shape you have just drawn
  stays picked up, so a fill or a colour chosen straight after drawing it is
  given to it; starting the next drawing puts it down.
- The **eraser** takes away what you click or rub over. **Clear bars** takes
  every drawing off the bars picked up.

A grid is laid over the bar you are drawing on, ruled in beats across and half
spaces down, and points snap to it. With **Guides** on, a point that comes
into line with a notehead, a barline, a staff line or another drawing snaps
into line, and a dashed line shows what it lined up with. The keys are the
ones drawing programs use:

| Key | While drawing |
|---|---|
| <kbd>Shift</kbd> | a straight line (every 45°), a square, a circle, an even bend |
| <kbd>Alt</kbd> | draw a line, rectangle or ellipse out from its middle |
| <kbd>⌘</kbd> / <kbd>Ctrl</kbd> held | put the point anywhere, off the grid and the guides |
| <kbd>⌘</kbd> / <kbd>Ctrl</kbd>-click | pick a bar up, to lay the grid over it |

<span class="menu-path">View → Drawing grid</span> lays the grid over the whole
score, drawing or not, and <span class="menu-path">View → Rulers</span> puts
rulers along the top and the side: bars and beats across, staff spaces down
from the top line of the staff under the pointer.

A drawing belongs to the bar it was started in. It is measured from that bar,
so it stays on the same music when the bars are spaced differently, is saved
in the `.gscore` file, prints in the PDF, and comes back with
<kbd>⌘Z</kbd> like any other change.

**Beside the staves.** A drawing may also be started in the margin to the left
of a staff — where a box round a word to the players goes, with an arrow to
each staff it is about. Start it left of the staff's first bar; an arrow begun
there can end on the staff. Such a drawing belongs to the staff it is beside
and is measured in staff spaces from where that staff's lines begin, so it
keeps its size and its place whatever is written in the first bar. It is
picked up, moved, restyled, saved and printed like any other.

The names of the staves stand in that margin too. For more room,
<span class="menu-path">File → Page setup…</span> has **Room left of the
staves**: so many staff spaces kept blank at the left of every system, outside
the names, with the staves starting that much further in. Drawings beside the
staves move with them.

## Staves and parts

<span class="menu-path">Score → Score setup…</span> is the fast start: pick
the instruments and Gscore lays the staves out in score order, brackets each
family and gives the piano its two staves.

After that, <span class="menu-path">Staff</span> adds, removes, hides,
reorders, and joins staves with a brace (one instrument) or a bracket (a
family). Staves that carry the same name are named once when they are joined,
between them, the way a piano's two are: pick up a bar on each (or drag across
them), then <span class="menu-path">Staff → Join staves</span>.
**Set instrument…** decides what a staff sounds like and what counts
as out of its range. **Instrument key…** sets the key the instrument is in by
itself — in B♭, a major ninth lower — for a part the list does not have in
that key; only that staff's notes and signature move.

Hiding a staff is how you get the rest of the orchestra out of the way. A
hidden staff is not drawn and not played — hearing what you have just put away
is no help — but the bars keep their length, so nothing shifts under you when
it goes or comes back. Which staves are hidden is saved with the score: it
opens the way it was left.

**Cross-staff writing**: <span class="menu-path">Edit → Cross staff</span>
moves a notehead to the staff above or below while it keeps belonging to the
line it is part of. The piano writing that needs it is the reason it exists.

<figure class="music">
<img src="images/manual-crossstaff.png" width="463" height="259" alt="A piano grand staff, two bars. In the first, a run of eighth notes in the left hand starts on the bass staff and climbs onto the treble staff, under one beam between the staves. In the second, two half-note chords whose lower notes are on the bass staff and upper notes on the treble staff, each joined by one stem.">
<figcaption><b>A left hand that climbs into the right hand's room</b>, in the first bar, and stays one beamed figure. In the second, a chord split between the staves is still one chord, with one stem.</figcaption>
</figure>

**Staves in different meters**: an alto in 5/4 over a second saxophone in
7/4 and a bass in 4/4, all on the same quarter note. Put the cursor on a
staff, choose <span class="menu-path">Insert → Time signature from here…</span>
(or click the staff's meter), tick **Only this staff** and pick the meter.
That staff then counts its own bars and the others keep theirs. Each staff
draws its own barlines solid, and where another staff's bar ends a dashed line
runs through it, so you can see where the others are. To take a line off one
staff, click it on that staff and choose **Invisible on this staff**: the other
staves keep it, and the dashed line between the staves stops at the ones that
still draw it. An invisible barline, in this or any score, is drawn in grey
while you are writing, so that you can see where it is and click it; it is
never printed or exported. To bring it back, click it on that staff and choose
**Dashed**. Each staff numbers its own bars above itself. A change of meter on
one staff, such as the bass going into 2/4 for a bar, moves only that staff's barlines. A note held over a dashed
line is drawn as two notes tied across it, as such scores are written by hand.
If the barlines move later, the two halves are joined again and cut where the
new line falls. Once one staff has a meter of its own, the time signature
window opens with **Only this staff** already ticked.

In such a score every bar is exactly as long as its meter, whatever
<span class="menu-path">Bar → Keep bars to the meter</span> says: the
barlines of one staff are what cut the bars of the others, so they cannot be
left to drift. Whatever is written past the end of a bar goes over the barline
and pushes the rest of that staff along with it. A bar written short keeps its
gap, though, and nothing after it moves back to fill it: everything after the
gap is that much late. While you are writing, a gap is drawn as a red rest as
long as what is missing, in the bar that is short; it is never printed or
exported, and it cannot be picked up, because it is not in the score. Write
the missing note there, or put the cursor in that bar and choose
<span class="menu-path">Bar → Close the gap</span>: the music after the gap
moves back to where the gap began. From a bar with no gap of its own, the
command closes the next one on that staff. The music moves as far as the next
gap and no further, so what was already in place after that stays in place and
that gap grows by as much; choose the command again to close it in turn, until
the staff has none left. Empty bars with music after them are closed the same
way. A red rest in the last bar of the piece is time missing at the very end:
there is nothing after it to bring back, so the command leaves it and says so,
and the notes that are missing are to be written there. A staff with a second voice after the gap is left alone, since only the
first voice would move.

**Parts** are the separate documents the score is printed as, one per stand.
The menu builds itself from the score; a score with none offers to make them,
and <span class="menu-path">File → Page setup…</span> has a per-part section
for what each part wants of its own page.

## Guitar, tab and drums

<span class="menu-path">Staff → Write as tablature…</span> turns a staff into
tab with a tuning. To have both — the notes and the tab under them, as guitar
music is printed — <span class="menu-path">Staff → Tablature below this
staff…</span> adds the tab beneath the staff the cursor is on, and
<span class="menu-path">Staff → Notation above the tab</span> adds the staff
over a tab. Either way the pair is one line of music written twice and held
once: a note written on the staff is a fret on the tab as it is written, and
a fret typed on the tab is a note on the staff. **Chord builder…** gives you a fretboard to click
fingerings onto; **Tab transposition…** handles an instrument that sounds
somewhere other than where it reads. Notes move between strings with
<span class="menu-path">Staff → Move note to the string above / below</span>.

<figure class="music">
<img src="images/manual-tab.png" width="530" height="248" alt="Two bars of eighth notes in G major on a treble staff, and under it a six-line guitar tab staff with the same notes written as fret numbers.">
<figcaption><b>Tablature below this staff.</b> One line of music, written twice and held once.</figcaption>
</figure>

<span class="menu-path">Insert → Tab</span> carries the marks: hammer-on,
pull-off, slide up and down, bends of a semitone or a whole tone, bend and
release, pre-bend, vibrato and wide vibrato, palm mute, let ring, natural,
artificial and pinch harmonics, tap, and the dead note.

Drum staves get input pads, because the lines name instruments rather than
pitches. Each pad shows the notehead its drum is written with — an x for the
cymbals, a circled x for the open hi-hat, a triangle for the cowbell — and the
letter that types it: while the cursor is on a drum staff, the letters type
the kit, the bass drum, snare and hi-hat on the keys under your fingers.

<figure class="music">
<img src="images/manual-drums.png" width="303" height="171" alt="One bar on a percussion staff. Eight hi-hat notes with x noteheads above the staff, stems up and beamed, with the snare drum on beats two and four in the third space; below, stems down, the bass drum in the bottom space.">
<figcaption><b>A drum staff.</b> The lines name drums, not pitches: hi-hat over the top line, snare in the third space, bass drum at the bottom. Hands stem up, feet stem down.</figcaption>
</figure>

| On a drum staff | |
|---|---|
| Write a drum | its pad's letter, or click the pad |
| Add a drum to the beat just written — the bass drum under a hi-hat | <kbd>Shift</kbd> + its letter |
| Add the lit pad's drum to the beat | <kbd>Ctrl</kbd>/<kbd>⌘</kbd>+<kbd>Space</kbd> |
| Gather several drums with the mouse, then write them as one beat | <kbd>Ctrl</kbd>/<kbd>⌘</kbd>+click each pad, then <kbd>Enter</kbd>; <kbd>Esc</kbd> lets them go |
| Change a drum to the next on its line — closed and open hi-hat, snare and side stick, ride and bell | <kbd>+</kbd> / <kbd>−</kbd> |

On a drum staff <kbd>s</kbd> and <kbd>t</kbd>, with <kbd>Shift</kbd> or
without, are drums; the slur and the tie are still on <kbd>;</kbd> and
<kbd>/</kbd>.

## Playing

| | |
|---|---|
| Play, pause, carry on | <kbd>Shift</kbd>+<kbd>Space</kbd> |
| Play from the beginning | <kbd>Ctrl</kbd>/<kbd>⌘</kbd>+<kbd>Shift</kbd>+<kbd>Space</kbd> |
| Stop | <kbd>Esc</kbd> |

Playback follows repeats and their endings, going round as many times as
the endings ask — 1. 3. 5. over one bracket and 2. 4. over the next is five
times round; a bar with a
repeat sign on it sounds as the bar it stands for, because the sign is an
instruction to the player and so it has to be one to the playback. Dynamics,
hairpins, accents, staccato, tenuto, slurs, trills and octave lines are all
heard, not just drawn. A cursor follows the music down the page and the
sounding notehead lights up.

The desktop builds carry a General MIDI soundfont, so instruments work the
first time with nothing to fetch; **Playback sound…** chooses another and
remembers it. Without a soundfont — in a browser, say — Gscore builds the
sound out of oscillators instead.

The same window makes one of your own instrument: **Record your own
instrument…** opens the microphone and takes it a note at a time. Play one
long, steady note, press **Stop**, and the note is drawn on a staff — in the
bass clef for an instrument that sits below middle C — with how long the
recording is and whether a held key can hold it. Each note has **Listen**,
**Record again** and **Remove**; played again, a note replaces the first go at
it, and **Record again** changes nothing if a different note is heard. A note
every three or four steps across the range is enough, since every key is
played from the recording nearest it. **Create the soundfont** writes it as an
`.sf2` in the `soundfonts` folder beside your scores, and the editor plays
through it from then on.

The instruments recorded before are listed at the top of that window with
their notes. Choose one to open it: its notes can be heard, played again,
taken away or added to, and **Save the changes** writes it back with the notes
you did not touch exactly as they were. A new instrument given the name of one
that is already there is never written over it unasked: the window says what
the other holds and offers to keep both, numbering the new one, or to replace
it.

Several instruments can go in one soundfont. Tick them in that list and press
**Combine the ticked ones into one soundfont…**: each goes in as it is, the
soundfonts they came from stay where they were, and a name that is taken is
asked about in the same way. Played through it, a staff is played by the
instrument in it that the staff is scored for — a flute staff by your flute, a
trumpet staff by your trumpet — which is what **Which instrument it is** is
for; left unsaid it is worked out from the name where the name says. An
instrument inside a combined soundfont is listed with the soundfont it is in,
and opens, plays and saves back there like any other, leaving the rest of that
soundfont alone.

**Metronome click** puts a click on every beat at the score's own speed. It
counts the beat the way a musician does: 6/8 clicks twice in a bar, not six
times, and a one-beat pickup gets one click rather than four. It is off until
you ask for it and then remembered between sessions.

**Play notes in…** is every way of playing music in, in one window. Choose
where the notes come from — a MIDI keyboard, or the microphone to sing,
whistle or play into — and how:

- **One note at a time.** Each note you play is written at the cursor with the
  length chosen in the toolbar, and the cursor moves on. Keys pressed
  together on a keyboard are a chord. Through the microphone, a note is
  written once it has been held steady for a moment; to write the same note
  twice, take a breath between them.
- **In time, with the click.** Put the cursor in the bar to start from and
  choose under **Shortest note** the quickest note you mean to play: a
  sixteenth unless you change it. A bar of clicks
  counts in at the score's tempo; play the passage, then press Esc or
  **Stop and write**. It is written from the start of that bar, over what was
  there: each note on the nearest step, notes tied over barlines, and a rest
  wherever you left a beat or more of silence. One Undo takes it back.
  Through the microphone it is one line of melody and never chords. The
  rhythm is read against the click, so play with it: a recording played
  into the microphone keeps its own tempo, not the score's, and its notes
  land between the clicks.

With the microphone, **Write it** moves everything an octave or two down,
which is where a whistle belongs. The first take in time through the
microphone asks you to clap on eight clicks, to learn how late your
microphone hears; **Check the microphone's delay…** does it again when the
microphone or the headphones change. Headphones are best, so that the
microphone does not hear the click. The window opens on what you chose last,
and the mark beside the menu entry says something is listening.

<span class="menu-path">Help → Sing or whistle notes in</span> skips the
window: it starts the microphone one note at a time, with the octave you
last chose, and choosing it again stops it.

### The playing plan

A chart is not always played as it lies. The melody is read through, the
band drops out for a drum solo, the same bars come round again with a staff
that was silent until then; two staves are written for one bass player, who
moves between them as they please. On paper that is a sentence over the
first system. <span class="menu-path">Play → Playing plan…</span> is where
it is said so that playback can follow it.

The window is a table: a row for each **step**, played one after another,
and a column for each staff.

- **Step** is what you call it — "Melody", "Drum solo" — and is for you.
- **Bars** is the stretch it plays, and **Times** how many times. Where the
  score has rehearsal marks, the small menu in front of the bars lets a step
  play **from a mark** instead: "B" is the bars from letter B up to the next
  mark. The bars are then filled in for you, and they follow the mark — move
  the next mark a bar later and the step is a bar longer.
- **Repeats** is there when the score has repeat signs in it. Ticked, the
  repeats and endings written in those bars are followed; unticked, the bars
  are played straight through. A form written between repeat signs is asked
  for once by leaving it unticked.
- A **tick under a staff** means that staff plays in the step. Clicking a
  staff's name at the top ticks it, or unticks it, in every step. A step
  with no staff ticked is a silence that is still counted — room for a solo
  nobody wrote down — and the row says so.

**Form, by rehearsal marks**, above the table, is the quick way in for a
tune called by its letters. Type the form the way it is said — `A-B-B-A-C`,
or `a b b a c`, or `Verse, Chorus, Verse` — and **Make the steps** writes
one row for each, in that order. The line beside it says which marks the
score has. Staves you had unticked for a mark stay unticked when the form is
made again. The field is there when the score has rehearsal marks; they are
put in with <span class="menu-path">Insert → Rehearsal mark</span>.

**Add a step** starts a new row as a copy of the one above, since the next
step is nearly always the same bars with different people playing. The
arrows move a step earlier or later. Under the table is what the plan comes
to: how many steps, how many bars, and how long it lasts.

**One player, several staves** is for staves written as alternatives for
one player. Tick them on one line; in the table their columns are tinted.
Where a step plays more than one of them, only one is heard at a time,
chosen afresh at every bar, and chosen differently each time you press Play.
**Another player** adds a line for a second such player.

For a tune with horns, piano and two bass staves for one bassist, a plan
might read:

| Step | Bars | Horns | Piano | After-solo line | Bass 1 / Bass 2 |
|---|---|---|---|---|---|
| Melody | 1–12 | ✓ | ✓ | | one of the two |
| Drum solo | 1–12 | | | | |
| After the solo | 1–12 | | | ✓ | one of the two |
| Last melody | 1–12 | ✓ | ✓ | | one of the two |

**Follow this plan when playing** at the top of the window, and
<span class="menu-path">Play → Follow the playing plan</span>, switch it on
and off. Off, the plan is kept and the score plays as written, so you can
hear either without making the plan again.

While a plan is followed, the step being played is shown beside the Play
button — "2/4 · Drum solo — nobody plays" — so a step that is a counted
silence is not taken for the sound having stopped. Playing from a bar
starts at the first step in which the staff the cursor is on is heard.

The plan changes nothing in the written music. It is saved in the `.gscore`
file, and the cursor, the MIDI file, a recording and a video all follow it.
Bars put in or taken out, and staves added, removed or moved, move what the
plan points at along with them. Where chord symbols are set to sound, the
ones written over a staff are heard in the steps that staff plays.

### Singing voices

A staff with words under it can be **sung**. <span class="menu-path">Play →
Singing voices…</span> is where a voice is fetched and where a staff is
given one.

Singing works on a Mac with Apple silicon, on Windows and on Linux. It does
not on a Mac with an Intel processor, in the browser, or in the static Linux
download made for Alpine; there the window says so, and a staff given a
voice is played by its instrument.

The voices are DiffSinger voices, made and published by the people who
recorded them. None comes with gscore. The window lists the ones gscore can
fetch for you; **Download** brings one in, with the two things it needs to
sing, and shows how far it has got. A voice is several hundred megabytes.
**Add a voice from a file…** takes any other DiffSinger voice, from the zip
file its maker publishes. **Remove** deletes a voice from the disk, and asks
first.

Under **Who sings**, choose a voice beside a staff, and the language its
words are in. That staff is then sung instead of played:

- It sings the staff's notes, one at a time: of the notes of a chord, the
  top one.
- It sings the lyrics under the notes, the first verse the first time a bar
  is played and the second verse the second time. A note with no syllable
  carries on the one before it.
- A word the voice does not know is sung on "la", and so is a staff with no
  words at all. A voice knows the words of the languages it lists and no
  others: a voice with English and Japanese will not pronounce French.

German and French are sung by the voices that were trained on them; the
window offers those languages for such a voice and for no other. No voice
brings a list of German or French words, so gscore reads the words from
their letters, with a small pronunciation model for each language (about
2 MB, from the OpenUtau project) that it fetches the first time a staff is
sung in it. In French, the e that speech drops is sung where it has a note
of its own: *lu-ne* under two notes is sung in two syllables. A name or a
rare word is sometimes read wrongly, as by a reader who has never met it.

You hear it when the score is played through a soundfont, and in a
recording, with the other staves playing as they always do. The first line
sung after gscore is opened takes a few seconds to begin, while the voice is
loaded; a line that has been sung once is kept, and plays at once the next
time.

Which voice sings a staff is saved in the `.gscore` file. Opened on a
computer that does not have the voice, the staff is played by its
instrument, and the window says the voice is not there.

Voices are kept in the **Voices** folder inside your Gscore folder. A voice
unzipped into that folder by hand is found as well.

Each voice belongs to its maker and has its own terms of use, linked from
the window; read them before publishing anything sung with it. The vocoder
the voices share is licensed for non-commercial use (CC BY-NC-SA 4.0).

## How the page is laid out

<span class="menu-path">File → Page setup…</span> sets the paper, and it is
kept with the score, because the paper decides how wide a system may be and so
how the music is laid out — not only how it is printed. Under **Layout** in
the same window are the most bars to a line, the space between staves and
between systems, and the room kept blank to the left of the staves, for
[drawings beside them](#drawing-on-the-score).

<span class="menu-path">Score → Engraving…</span> is every spacing the
engraver uses, in staff spaces, each with a picture showing in red the
distance it sets. Every change redraws the page at once. If you have opinions
about engraving, this is where they go; if you do not, the defaults are
Bravura's own and you can leave it alone for ever.

<figure class="shot">
<img src="images/readme-engraving.png" alt="The Engraving window open on its
Slurs and ties page: a list of pages down the left, and on the right each
measurement with its value and a small picture of a slur or tie with the
distance it sets drawn in red.">
<figcaption><b>Score → Engraving…</b>, on the page for slurs and ties. The red
in each picture is the distance the number beside it sets.</figcaption>
</figure>

What you set there is the score's own and is saved in its file. To use the
same measurements in other scores, **Save as a profile…** keeps them under a
name, on your machine: the score then follows the profile, and so does any
other score you choose it for in the **Profile** list. **Make it the default**
has every score follow it that names no other — new ones included — and a
score that should not can be set to *Gscore's own style*. A score's own
measurements still go over its profile, field by field. Only the profile's
name travels in the file: opened where that profile is not kept, the score is
engraved by the default there, and the window says so.

Slurs and ties have a page of their own: how heavy each is at its middle and
at its tips, how high it may rise and how quickly, how level the middle of a
long slur runs, how far a tie stands off its note and the least length it is
given.

Beams are grouped the way printed music groups them: eighths by the half bar
in four-four, anything shorter a beat at a time. A beam slants with a figure
that rises or falls and lies level over one that turns back on itself, and
*How far a beam may slant*, on the Beams page, scales the slant — nothing at
all sets every beam level.

<span class="menu-path">Score → Lines of music…</span> says where a line of
music ends, overruling the engraver's fitting — and pins those bars so they
stop moving about.

<span class="menu-path">Score → Bar numbers…</span> sets how often numbers are
printed and whether they are boxed. The count restarts at each movement
already; the dialog is for the rest — a section a publisher numbered
separately, or a study that begins again at one.

<span class="menu-path">View → Multi-measure rests</span> counts a run of
silent bars as one bar with a number over it. It is off while writing, because
a bar that is not drawn is a bar you cannot click in, and on for the printed
part, because a player counting fourteen empty bars is a player who loses
count. The print and export dialogs ask for it separately for that reason.

<figure class="music">
<div class="pair">
<div><b>Off</b><img src="images/manual-multirest-off.png" width="854" height="106" alt="Eight bars: a whole note, six bars of whole rests, and a whole note."></div>
<div><b>On</b><img src="images/manual-multirest-on.png" width="431" height="125" alt="The same music in three bars: a whole note, one wide bar with a thick bar across the middle line and a 6 over it, and a whole note."></div>
</div>
<figcaption><b>Six bars of rest, drawn as they are and counted as one.</b></figcaption>
</figure>

## What the score remembers about how you were reading it

A `.gscore` file carries the drawing options it was saved with: pages or
strip, staff names, bar numbers, multi-measure rests, the tempo marking, the
beat marks, concert pitch, and the note colours. Open the file again — on
another machine, by somebody else — and it comes back looking as it was left.

It is kept for the same reason the cursor position is: it is work you did on
*this* score. Turning the beat marks on to pick apart a syncopated entry, or
colouring a part for a pupil, is a decision about this piece, and having to
make it again every time the file is opened is wearing.

Two rules follow from that, and they are worth knowing:

- **A file that says nothing is left alone.** Every score written before this
  existed, and every score imported from any other format, carries no view at
  all — and is drawn however your own settings and the defaults say. "Nothing
  recorded" and "everything turned off" are different answers.
- **Where a file names colours, those are the ones drawn.** Your own palette
  is the default for scores that have not been given one, not an override of
  those that have. Change the colours while such a score is open and your
  choice lands on it, because choosing a colour is an instruction about what
  is in front of you.

What is deliberately *not* kept with the score is the zoom. How large the
music is drawn is a fact about the screen in front of you rather than about
the piece — the same score wants one size on a laptop and another on a
monitor — so it stays with you, as the interface scale does.

## Reading aids

These change what *you* see. None of them changes the music.

<figure class="shot">
<img src="images/colours-and-beats.png" alt="The same score as before with
every notehead coloured by its note name, and a small blue arrow over every
beat of every bar.">
<figcaption><b>Note colours and the metronome marking, both on.</b> The music
is the same music; only what is drawn over it has changed.</figcaption>
</figure>

- **Note colours…** — a colour per note name. C sharp takes C's colour; every
  octave matches; it is kept both as your own default and in the score you
  save, so every score you open is coloured that way and a part you send
  arrives as you prepared it; and it prints. See
  [things only Gscore does](only-gscore.md#6-colours-that-teach-reading-and-print).
- **Metronome marking** — an arrow over every beat, where the beat falls in
  that bar. The same rule the metronome click counts by, so what you see and
  what you hear cannot disagree. The arrows stand over the top staff. To read
  a staff lower down against them, click any arrow: a line is drawn from every
  arrow down through all the staves of the system. Click again and each beat
  is shaded instead, in two colours turn about; a third click is the arrows
  alone again. The choice is kept in the score with the other drawing options.
- **Tempo marking** — the "Andante ♩ = 58" over the first bar. Taking it off
  does not change the speed.
- **Concert pitch** — the score as it sounds.
- **Staff names**, **Measure numbers** — ticks.
- **Flute fingerings…** and <kbd>F2</kbd> — every fingering the instrument
  has, with how far out of tune each comes and how many keys it is from the
  standard, trills included.
- **Interface size** and the zoom slider — the first is how big the menus and
  panels are drawn, which is a fact about your screen; the second is how big
  the music is.

## Templates

<span class="menu-path">File → New score…</span> shows a page for every
template, grouped: solo instruments, chamber groups, choirs, orchestras,
bands, jazz (a lead sheet, a combo, a big band) and popular line-ups. Each
is laid out the way it is printed — the staves in order, each family
bracketed, a piano on its two staves at the foot of a duo or a choir. Type in
the search box to narrow them by name, group or instrument; **Blank** is the
first, and is one staff as New always gave.

<span class="menu-path">File → Save as template…</span> keeps the score as it
stands — staves, key, meter, page setup, anything written in it — in
`Documents/Gscore/Templates`, and offers it at the top of the gallery from
then on. Give it a section and it goes in a folder of that name, listed under
it: a folder inside `Templates` is a section, two deep at most
(`Jazz / Small groups`). Moving the files about in the Finder or Explorer
sorts them the same way. A score started from a template is new and
untitled; saving it asks where, and never writes over the template.

## Fonts

<span class="menu-path">Score → Fonts…</span> chooses what the score is drawn
in. **Music**: Bravura, the engraved look, or Petaluma, the handwritten look
of a jazz chart. **Chord symbols**: the score's own type, or Petaluma Script,
the hand that goes with Petaluma. The music is spaced by the font it is drawn
in — Petaluma's sharps and noteheads are wider than Bravura's — so a change
lays the score out again, and the PDF carries the fonts it was set in. The
choice is saved with the score. The **Lead Sheet** template starts in
Petaluma with its chords in Petaluma Script.

<figure class="music">
<div class="pair">
<div><b>Bravura</b><img src="images/manual-font-bravura.png" width="438" height="138" alt="Two bars of a lead sheet in F with the chords Fmaj7, Dm7, Gm7 and C7, drawn in Bravura: engraved noteheads and clef, chord names in the score's own type."></div>
<div><b>Petaluma</b><img src="images/manual-font-petaluma.png" width="441" height="139" alt="The same two bars in Petaluma, which looks written with a pen, the chord names in Petaluma Script, a matching hand."></div>
</div>
<figcaption><b>The same two bars in each music font.</b> The handwritten one is
wider, so the bars are spaced again to fit it.</figcaption>
</figure>

## Import and export

<figure class="music">
<img src="images/manual-formats.svg" width="760" height="552" alt="What Gscore opens and what it writes. Opens with File, Open: ABC, Dorico, Finale, GUIDO, Guitar Pro, Humdrum, LilyPond, Maestro, MEI, MIDI, MuseScore, MusicXML, NoteWorthy, Philip&rsquo;s Music Writer, Power Tab, Sibelius and ASCII tab. Imports with File, Import: PDF and scans or photographs of pages. Writes with File, Export: PDF, SVG, a web page, MIDI, MusicXML, ABC, LilyPond, GUIDO, Philip&rsquo;s Music Writer and FLAC audio. Its own files are .gscore.">
<figcaption><b>In and out at a glance.</b> The detail, and what each reader leaves behind, is below.</figcaption>
</figure>

Reads: ABC, Dorico (`.dorico`), Finale `.musx` and the older `.mus`, GUIDO, LilyPond (`.ly`), MuseScore
`.mscz`/`.mscx`, MusicXML (`.musicxml`, `.xml`, `.mxl`), NoteWorthy
`.nwctxt`/`.nwc`, Guitar Pro (`.gp3`, `.gp4`, `.gp5`, and 7 and 8's `.gp`), Power Tab
(`.ptb`, from Power Tab Editor 1.7), Philip's Music Writer (`.pmw`), Sibelius (`.sib`, saved by Sibelius 3,
or by Sibelius 8.6 to 2022.5), Maestro (`.maestro`), MEI (`.mei`, MEI 2013 to 5.1,
every movement), Humdrum `**kern` (`.krn`, as KernScores keeps Bach, Mozart
and Beethoven), MIDI (`.mid`, `.midi`, `.kar`),
ASCII tablature (`.tab`, `.btab`, `.txt`), and `.gscore`.
A MIDI file is a performance rather than a score, so Gscore writes it down
the way someone taking dictation would: each track a staff (a piano playing
both clefs on two), the rhythm on sixteenths, thirty-seconds or triplets
beat by beat, a held note in a voice of its own, an upbeat as a short first
bar, and the pitches spelled in the file's key. Pedalling and lyrics are not
read, and it says so.
A Sibelius file from another release says which one saved it; from Sibelius,
<span class="menu-path">File → Export → MusicXML</span> opens in Gscore
whatever the release. What is not a score file yet goes through
<span class="menu-path">File → Import</span>: a PDF, pictures of pages —
`.png`, `.jpg`, scans and photographs, several at once and put in order —
or their addresses on the web. They are read by homr, a separate program
Gscore runs for you; [scanned pages](scanned-pages.md) says where it comes
from and what to expect. A PDF from a notation program asks which way to
read it: from its glyphs, exact and with every part, or as pictures, with
the slurs and dynamics but at the risk of the parts being folded together.
Without homr the glyphs are read.

Writes: PDF, SVG, web page, MIDI, MusicXML (compressed or not), ABC,
LilyPond, GUIDO, Philip's Music Writer (`.pmw`), and audio as FLAC.

An import never refuses a file. What it could not read is listed under
<span class="menu-path">Help → Lines that could not be read</span>, and
everything around it is imported. What was read and is only drawn Gscore's
own way is listed there too, without a warning in front of the score.

### A work in several movements

Several scores can live in one `.gscore` file: the movements of a sonata, a
set of studies, a book of songs. Each is a score of its own, with its own
title, staves, key and meter, and the file keeps them in order. Gscore calls
them the movements of a work.

**To make one**, have each score open in a tab of its own, then save the tabs
together:

1. Write or open the first score.
2. Choose <span class="menu-path">File → New score…</span> or
   <span class="menu-path">File → Open…</span> for the next one. A score
   brought in while another is open, and has something in it, opens in a new
   tab beside it.
3. Choose <span class="menu-path">File → Save tabs together…</span>, tick the
   scores that belong to the work, put them in order with the arrows, and
   save. The score in front is ticked to begin with; the others are listed
   under it.

<figure class="shot">
<img src="images/book-tabs.png" alt="The Gscore window with two tabs under
the menu bar, one for each of two songs. The second tab is in front and shows
its score.">
<figcaption><b>Two scores, two tabs.</b> Each is still a score by itself,
until they are saved together.</figcaption>
</figure>

<figure class="shot">
<img src="images/dialog-together.png" alt="The Save tabs together window,
listing the two open scores, both ticked, each with an up and a down arrow,
and Cancel and Save buttons.">
<figcaption><b>File → Save tabs together.</b> The scores ticked become the
movements of one file, in the order listed.</figcaption>
</figure>

The window lists what is open. The movements that came out of the same file
are ticked already, in their order, and anything else open is listed under
them, to be added. From then on the scores ticked are the movements of that
file: each tab is named for its movement, saving any one of them saves the
whole work, and a movement whose tab is closed is kept as the file has it.

**To add a score later**, open or start it in a new tab the same way. Then go
back to a tab that is one of the work's movements and choose
<span class="menu-path">File → Save tabs together…</span> from there: the
movements are ticked and the new score is listed under them. Tick it, move it
to its place, and save; the work's own file is the one offered, and saving
there replaces it with the longer work. Asked from the new tab instead, the
window starts with that score alone ticked and offers a file named for it. A
new tab is not part of the work until this is done: until then it is a score
by itself.

**Opening such a file**, Gscore asks how: each movement in a tab of its own,
named for the movement, or one under another in one tab, the way a book of
tunes is. It can be told to do the same every time;
<span class="menu-path">File → Settings…</span> changes the answer, back to
being asked included. A Dorico project of several flows is opened the same
two ways. A book of tunes — an ABC file — is always one document.

<figure class="shot">
<img src="images/dialog-movements.png" alt="A window headed This file holds 2
movements, with two choices, Each in a tab of its own, and One under another
in this tab, a box to tick to do this every time without asking, and an Open
button.">
<figcaption><b>Opening a file of several movements.</b> In tabs, or all down
one page.</figcaption>
</figure>

Saving together is something asked for, not what saving does.
<span class="menu-path">File → Save as…</span> in any one tab still saves
that movement by itself, as a file of its own, named for the work and the
movement so that fourteen of them are not offered the same name.

A `.gscore` file is a ZIP of readable text that is *also* a valid PDF — rename
it `.pdf` and it opens in anything. [The format](gscore-format.md) has the
details; <span class="menu-path">File → Settings…</span> turns the PDF off if
you would rather not pay for it on every save.

For putting music in a web page, see [embedding](embedding.md).

### Work that was not saved

While a score has changes that are not saved, Gscore keeps a copy of it every
few seconds in a folder of its own beside its settings — never over your file,
which changes only when you save. If Gscore stops before you have saved — a
crash, a power cut, the application quit — it offers the work back the next
time it starts: open it, to save where it came from, or throw it away. A copy
goes as soon as the score is saved, its tab is closed, or you answer Gscore's
question about it on the way out. A locked score's copy is locked with the
same password.

## Analysis

Eight windows that read the music back to you: **Harmonics**, **Range**,
**Keys and modulations**, **Shape of the piece**, **Voice leading**,
**Spacing**, **Rhythm and metre**, **Melodic shape**. The
[tour](tour.md#analysis--the-menu-no-other-notation-editor-has) describes what
each is for.

### Scales to practise

<span class="menu-path">Analysis → Scales to practise…</span> answers what a
chart leaves to the player: which notes go with each chord. Choose who it is
for — a staff of the score, which gives its clef and the key its instrument
reads in, or any instrument from the list — and a sheet opens in a tab of its
own. Every chord symbol of the piece is on it once, in the order they first
come, with its scale under it: up to the octave in one bar and back down in
the next, written as that instrument reads it, so an alto saxophone's sheet
is a sixth above the piano's. The chord symbols are left as the chart has
them. The sheet is a score like any other — play it, loop it, print it,
change it — and the piece it came from is not touched.

Which scale:

- A symbol with a second chord in square brackets, **Gm7[Am7]**, is given
  the notes of both chords together — G A B♭ C D E F — which is what that
  way of writing means.
- A chord on its own is given the scale it is first taught with: the major
  scale for a major chord or a major seventh, the Dorian for a minor or a
  minor seventh, the Mixolydian for a dominant, the Locrian for a
  half-diminished, the melodic minor for a minor chord with a major seventh,
  the eight-note scale for a diminished, and the altered scale for "alt".
  Whatever the symbol alters — ♭9, ♯11, ♯5 — is altered in the scale.

A symbol that cannot be read as a chord is left off, and the status line says
which.

## Scripting

<span class="menu-path">Insert → Script console…</span> — a handful of verbs
and the whole of JavaScript.

| Verb | Does |
|---|---|
| `note(pitch, len)` | writes a note — `note("c#4", 8)` |
| `rest(len)` | a rest |
| `chord(pitches, len)` | `chord(["c4","e4","g4"], 4)` |
| `bar()` | starts a new bar |
| `staff(instrument, opts)` | adds a staff |
| `drum(which, len)` | a drum, by name |
| `step(n, len)` | an interval from the note before |
| `write(line)` | a line of the typing language — anything the verbs miss |
| `run(name)` | any command the editor has, by its name in the shortcuts window |
| `measure(n, staff)` | reads what is written *on* a bar: clef, key, meter, mark, tempo, barline |
| `staves()`, `selection()` | reads the score and what is picked up |
| `chordNotes(symbol, octave)` | what a chord symbol is made of |
| `draw(picture, caption)`, `progress(done, total)` | show something while it runs |

The verbs are synchronous and they queue: `note()` remembers that a note was
asked for, and the whole queue is sent in order when the script finishes. That
is what lets a script read as music rather than as plumbing — no `await`
anywhere to forget. The cost is that what a script *reads* is the score as it
stood when the script began, which is worth knowing before you write a loop
that depends on it.

Limits, all deliberate: one script is one undo; there is a budget, so a loop
that writes for ever stops and says so; and the file, undo, playback and
window commands are not a script's to run.

<p class="warn"><b>A score may carry scripts, and opening it never runs
them.</b> They are shown, unrun, for you to read and run yourself.</p>

Whatever is in your `Gscore/plugins` folder appears in the
<span class="menu-path">Scripts</span> menu. Putting a file there is
installing it.

[Writing scripts](scripting.md) is the whole of it: a script built from
nothing to the menu, more examples to copy, everything a script can read,
and how to run one from the command line with `gscore -run`.

## Settings and the keyboard

<span class="menu-path">File → Settings…</span> holds the few things kept
between sessions: the interface language, and whether a saved `.gscore`
carries a PDF of itself. Your soundfont choice, note colours, interface size,
metronome and keyboard changes are remembered too.

<span class="menu-path">Help → Find a command…</span> answers "where is
it": type a word and every menu entry that has to do with it is listed with
the menu it is in — one word is often several commands, and which one is
wanted depends on what you are about to do. Choose one and its menu opens
with a ring round the entry. In the Mac application the menu bar is the
system's, and so is this: the Search field at the head of the Help menu
finds an entry anywhere on the bar and points at it.

<span class="menu-path">Help → Keyboard shortcuts</span> lists every binding
and lets you change any of them: click Change and press the keys you would
rather use. Only your changes are stored, so the defaults can improve under
you rather than being frozen to whatever Gscore did the day you first ran it.

<figure class="shot">
<img src="images/dialog-shortcuts.png" alt="The Keyboard shortcuts window,
listing the writing commands: Space writes the note the palette is showing,
Enter a rest of the same length, and so on, each with a Change button.">
<figcaption><b>Help → Keyboard shortcuts.</b> Every binding, grouped by what
it is for.</figcaption>
</figure>

### The whole keyboard

<kbd>Mod</kbd> is <kbd>⌘</kbd> on a Mac and <kbd>Ctrl</kbd> everywhere else.

**Writing**

| | |
|---|---|
| <kbd>Space</kbd> | write the note the palette is showing |
| <kbd>Enter</kbd> | a rest of the same length |
| <kbd>Mod</kbd>+<kbd>Space</kbd> | another notehead on the note just written |
| <kbd>Tab</kbd> | end the bar here |
| <kbd>m</kbd> | add a bar at the end |
| <kbd>Backspace</kbd> | delete what is picked up |
| <kbd>i</kbd> | write with the mouse, rather than point with it |
| <kbd>Mod</kbd>+<kbd>k</kbd> | type the music in, at the cursor |

**Selecting and moving**

| | |
|---|---|
| <kbd>←</kbd> <kbd>→</kbd> | back / on one note, or move the selection |
| <kbd>Shift</kbd>+<kbd>←</kbd> <kbd>→</kbd> | grow the selection |
| <kbd>↑</kbd> <kbd>↓</kbd> | up / down a step |
| <kbd>Shift</kbd>+<kbd>↑</kbd> <kbd>↓</kbd> | up / down an octave |
| <kbd>Alt</kbd>+<kbd>↑</kbd> <kbd>↓</kbd> | move the note itself a step |
| <kbd>Mod</kbd>+<kbd>←</kbd> <kbd>→</kbd> | move the notes earlier / later |
| <kbd>Mod</kbd>+<kbd>a</kbd> | pick up the whole staff |
| <kbd>Esc</kbd> | stop playing, or let go of the selection |
| <kbd>j</kbd> or <kbd>Mod</kbd>+<kbd>g</kbd> | go to a bar |

**The file and the window**

| | |
|---|---|
| <kbd>n</kbd> <kbd>o</kbd> <kbd>p</kbd> | new, open, print |
| <kbd>Ctrl</kbd>/<kbd>⌘</kbd>+<kbd>S</kbd> | save |
| <kbd>Shift</kbd>+<kbd>P</kbd> | export as PDF |
| <kbd>e</kbd> | export as SVG |
| <kbd>Shift</kbd>+<kbd>H</kbd> | export as a web page |
| <kbd>f</kbd> or <kbd>F11</kbd> | fill the screen |
| <kbd>Mod</kbd>+<kbd>+</kbd> / <kbd>-</kbd> / <kbd>0</kbd> | bigger, smaller, usual size |
| <kbd>Mod</kbd>+<kbd>z</kbd> / <kbd>Mod</kbd>+<kbd>Shift</kbd>+<kbd>z</kbd> | undo, redo |

## Where next

<div class="next-chapter">
<img src="../icon.png" alt="">
<p><span class="where">Next chapter</span>
<a href="glossary.html"><b>Index of musical terms</b></a> — every musical word
used in this documentation, in alphabetical order, explained in a
sentence.</p>
</div>
