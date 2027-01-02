/*
 * app-typing.js
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * Typing music in.
 *
 * One piece of the editor, which is app.js and the app-*.js files beside it:
 * one program in one scope, loaded in the order index.html lists them. See
 * the head of app.js.
 */

/* ---------- typing music in ---------- */

// A line you type the music into, standing where the cursor is.
//
// NoteWriter II had one of these in 1988 and called it the command window:
// a line where you typed a short code for any symbol and it appeared. What
// made it fast was that your hands never left the keys — the review of it
// says the program is "easy to use and fast" for anybody who already knows
// how to write music, and that is the whole idea. Pointing at a staff is
// slow because a note is two facts, which pitch and how long, and a mouse
// can only say one of them at a time.
//
// What is typed here is the same two facts in the order a musician says
// them: how long, then which notes. "4 c d e f" is four quarter notes
// climbing. The length is sticky, the way a tool is, so a tune in quavers is
// "8" once and then letters.
//
// A number on its own is a length and a number inside a note is its octave:
// "4 c4" is a quarter note on middle C. That is the one thing to learn, and
// it is the reason lengths are numbers at all — the letters are needed for
// the notes, and e is the note E long before it is an eighth.
//
// Notes sounded together are a chord, and go in brackets: "2 [ceg]" is a
// half-note triad. ABC notation has written them that way since the 1990s,
// as has everyone who copied it — the same reason the barlines and the
// flats are spelled the way they are here — so for anybody who types music
// there is nothing in it to learn.

// typeHint is what the bar says it will take, shown under it.
const typeHint =
  "8abcdef — lengths 1 2 4 8 16 32, dotted 4. · letters a–g, with # for a " +
  "sharp, _ for a flat and n for a natural, and an octave: f#3 · " +
  "[ceg] the notes of a chord, from the bottom up · " +
  "+3 −2 for an interval from the note before · r rest · | next bar, || |: :| |] the barline it ends with · " +
  "tie, slur, stacc, ten, accent on everything after them, and off again · " +
  "abc … writes the rest of the line as ABC notation · " +
  "or the name of any command";

// typeBudget is how many things one line may write.
//
// A line is a phrase somebody typed, not a program: that is what the console
// is for. A thousand would be a mistake, and a mistake that takes a thousand
// notes back one at a time is a mistake nobody forgives.
const typeBudget = 256;

// MENU_DRAWINGS are the pictures for the entries that are not music.
//
// Cut, copy, paste, undo and the rest are not notation: a music font has
// no glyph for them, because scissors are not a thing anybody writes on a
// staff. They are drawn here instead, into the same 24-point square the
// music glyphs are fitted into, so the column of pictures stays a column.
//
// In the colour of the words rather than the red kept for marks. That red
// means "this is what the entry writes on the music"; these write nothing
// on the music, they move it about.
//
// Line drawings, one weight, no fill: at this size a solid shape is a
// blob, and the music glyphs beside them are strokes too.
// REMOVE_MARK is the picture every "take it away" entry carries.
//
// One picture for all of them rather than twelve. The entries differ in
// which mark they remove, and the words beside them say which; what they
// have in common is the only thing a drawing can show. A struck-through
// staccato and a struck-through tenuto are, at this size, two identical
// dots behind a stroke.
const REMOVE_MARK = '<circle cx="12" cy="12" r="8.5"/><path d="M6 18 18 6"/>';

const MENU_DRAWINGS = {
  // A globe: pages fetched from the web.
  "import-web": '<circle cx="12" cy="12" r="8.5"/>' +
    '<path d="M3.5 12h17M12 3.5c3.2 3 3.2 14 0 17M12 3.5c-3.2 3-3.2 14 0 17"/>',
  // A page with its corner turned, for a PDF.
  "import-pdf": '<path d="M6 3h8l4 4v14H6z"/><path d="M14 3v4h4"/>',
  // Two pictures, one behind the other, for the pages of a scan.
  "import-images": '<rect x="3" y="7" width="13" height="13" rx="1"/>' +
    '<path d="M7 4h13v13"/><path d="M5 17l3.5-4 2.5 3 2-2 3 3"/>',
  // A hairpin written as the word: the wedge's two lines, broken, which
  // is the marking it stands for drawn the way it is printed — a word and
  // a broken line. The open end says which of the two it is.
  "hairpin-cresc-words": '<path d="M3 12 21 6" stroke-dasharray="2.5 2"/>' +
    '<path d="M3 12 21 18" stroke-dasharray="2.5 2"/>',
  "hairpin-dim-words": '<path d="M21 12 3 6" stroke-dasharray="2.5 2"/>' +
    '<path d="M21 12 3 18" stroke-dasharray="2.5 2"/>',
  // A fingering chart: the row of holes along an instrument, some
  // stopped and some open, which is what every chart in every method
  // book looks like and what the window draws.
  "flute-chart": '<line x1="2.5" y1="12" x2="21.5" y2="12"/>' +
    '<circle cx="6" cy="12" r="2.6" fill="currentColor"/>' +
    '<circle cx="12" cy="12" r="2.6"/>' +
    '<circle cx="18" cy="12" r="2.6" fill="currentColor"/>',
  undo: '<path d="M4.5 11h9.5a5 5 0 0 1 0 10H9"/><path d="M8.5 6.5 4 11l4.5 4.5"/>',
  redo: '<path d="M19.5 11H10a5 5 0 0 0 0 10h4.5"/><path d="M15.5 6.5 20 11l-4.5 4.5"/>',
  // Round and back to where it started: the same again.
  "repeat-last": '<path d="M19.5 12a7.5 7.5 0 1 1-2.6-5.7"/>' +
    '<path d="M17.5 2.5v4.5H13"/>',
  // Blades and handles, which is the one picture everybody reads as cut.
  cut: '<circle cx="6.5" cy="18" r="2.7"/><circle cx="17.5" cy="18" r="2.7"/>' +
    '<path d="M8.4 16 18 4"/><path d="M15.6 16 6 4"/>',
  copy: '<rect x="9" y="9" width="11" height="12" rx="2"/>' +
    '<path d="M15 6V5a2 2 0 0 0-2-2H6a2 2 0 0 0-2 2v9a2 2 0 0 0 2 2h1"/>',
  // A clipboard with a picture on it: the board and its clip say where the
  // thing is coming from, and the hill and the sun inside say what it is.
  "symbol-paste": '<rect x="5" y="4.5" width="14" height="17" rx="2"/>' +
    '<path d="M9.5 4.5V3.6a2.4 2.4 0 0 1 5 0v.9z" fill="currentColor"/>' +
    '<path d="M8 17.5l3.2-4 2.3 2.6 1.6-1.8 2.1 3.2z" fill="currentColor"/>' +
    '<circle cx="15.6" cy="9.6" r="1.5"/>',
  paste: '<path d="M9 4H7a2 2 0 0 0-2 2v13a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V6a2 2 0 0 0-2-2h-2"/>' +
    '<rect x="9" y="2.5" width="6" height="4" rx="1"/>',
  // The key it is on, with what it does to what is under it.
  delete: '<path d="M21 5H9l-6 7 6 7h12a1 1 0 0 0 1-1V6a1 1 0 0 0-1-1z"/>' +
    '<path d="M12.5 9.5 18 15M18 9.5l-5.5 5.5"/>',
  // What is being picked up, with the dashes that mean picked up: a whole
  // staff, and a stretch of one.
  "select-all": '<path d="M4 9h16M4 13h16" opacity=".55"/>' +
    '<rect x="2" y="5" width="20" height="14" rx="2" stroke-dasharray="3 2.5"/>',
  "select-region": '<path d="M2 12h20" opacity=".55"/>' +
    '<rect x="7" y="5" width="10" height="14" rx="2" stroke-dasharray="3 2.5"/>',

  /* Files. A page, a folder and a floppy disc: nobody has put a disc in a
   * machine for twenty years and everybody still reads it as save, which
   * is the only thing an icon has to do. */
  "new": '<path d="M13.5 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8.5z"/>' +
    '<path d="M13.5 3v5.5H19"/>',
  "open": '<path d="M3 7.5A1.5 1.5 0 0 1 4.5 6h4L11 8.5h8.5A1.5 1.5 0 0 1 21 10v8a1.5 1.5 0 0 1-1.5 1.5h-15A1.5 1.5 0 0 1 3 18z"/>',
  "save": '<path d="M5 4h11l3.5 3.5V19a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1V5a1 1 0 0 1 1-1z"/>' +
    '<path d="M8 4v5h7V4"/><path d="M7.5 20v-6h9v6"/>',
  // The disc with a line of writing on its label: saved, and said what.
  "save-note": '<path d="M5 4h11l3.5 3.5V19a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1V5a1 1 0 0 1 1-1z"/>' +
    '<path d="M8 4v4h7V4"/><path d="M8 13.5h8M8 16.5h5"/>',
  // A clock run backwards: what the score was.
  "versions": '<path d="M4.5 12a7.5 7.5 0 1 0 2.4-5.5"/><path d="M4.5 4.5v3.5H8"/>' +
    '<path d="M12 8v4.2l2.6 1.8"/>',
  // The same disc with a nib on it: saved, but under a name you choose.
  // An A beside a note: the type and the music, which is what is chosen.
  "score-fonts": '<path d="M3 19 7.5 5h1L13 19M4.6 14h6.8"/>' +
    '<circle cx="17.5" cy="17" r="2.2"/><path d="M19.7 17V6"/>',
  // A page with its staves ruled and nothing on them: what a template is.
  "save-template": '<rect x="5" y="3" width="14" height="18" rx="1"/>' +
    '<path d="M8 8h8M8 10h8M8 14h8M8 16h8"/>',
  "save-as": '<path d="M5 4h9l3 3v4"/><path d="M4 5v14a1 1 0 0 0 1 1h5"/>' +
    '<path d="M8 4v4h5V4"/><path d="M19.5 12.5 13 19l-3 1 1-3 6.5-6.5a1.8 1.8 0 0 1 2.5 2.5z"/>',

  // Several discs, one behind another: the tabs, saved as one.
  "save-together": '<path d="M8 7h8.5l2.5 2.5V19a1 1 0 0 1-1 1H8a1 1 0 0 1-1-1V8a1 1 0 0 1 1-1z"/>' +
    '<path d="M10 7v3.5h5V7"/><path d="M4 16V5a1 1 0 0 1 1-1h9"/>',

  /* Writing the music out as something else. Four pictures and not nine:
   * the kinds of thing differ, the formats within a kind do not, and nine
   * drawings that each claimed to mean a particular file extension would
   * be nine guesses for a reader to make where the words beside them say
   * it outright. A page you look at, a page of markup, a keyboard and a
   * loudspeaker is the whole of the difference that can be drawn. */
  "save-pdf": '<path d="M13.5 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h4"/>' +
    '<path d="M13.5 3v5.5H19V12"/><path d="M14 18h7"/><path d="M18 15l3 3-3 3"/>',
  "save-svg": '<path d="M13.5 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8.5z"/>' +
    '<path d="M13.5 3v5.5H19"/><path d="M8 17.5c1.6-5 6.4-5 8 0"/>' +
    '<circle cx="8" cy="17.5" r="1.3"/><circle cx="16" cy="17.5" r="1.3"/>',
  /* A link: two rings of a chain, which is what every program draws for
   * one and so what somebody looks for. */
  "share-link": '<path d="M10 14a4.5 4.5 0 0 0 6.4 0l3-3a4.5 4.5 0 0 0-6.4-6.4l-1 1"/>' +
    '<path d="M14 10a4.5 4.5 0 0 0-6.4 0l-3 3a4.5 4.5 0 0 0 6.4 6.4l1-1"/>',
  "save-page": '<rect x="3" y="5" width="18" height="14" rx="2"/>' +
    '<path d="M3 9h18"/><circle cx="6.3" cy="7" r=".9"/><circle cx="9.1" cy="7" r=".9"/>',
  "save-musicxml": '<path d="M13.5 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8.5z"/>' +
    '<path d="M13.5 3v5.5H19"/><path d="M10.5 12.5 8 15l2.5 2.5"/><path d="M14 12.5 16.5 15 14 17.5"/>',
  "save-mxl": '<rect x="3" y="7" width="18" height="13" rx="2"/><path d="M3 11h18"/>' +
    '<path d="M10 15 8 17l2 2"/><path d="M14 15l2 2-2 2"/>',
  "save-abc": '<path d="M13.5 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8.5z"/>' +
    '<path d="M13.5 3v5.5H19"/><path d="M8.5 13h7M8.5 16h7M8.5 19h4"/>',
  "save-lilypond": '<path d="M13.5 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8.5z"/>' +
    '<path d="M13.5 3v5.5H19"/><circle cx="10" cy="17.5" r="2.1"/><path d="M12.1 17.5v-5.5"/>',
  "save-guido": '<path d="M13.5 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8.5z"/>' +
    '<path d="M13.5 3v5.5H19"/><path d="M11 12.5H9.4v6H11"/><path d="M14 12.5h1.6v6H14"/>',
  "save-pmw": '<path d="M13.5 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8.5z"/>' +
    '<path d="M13.5 3v5.5H19"/><path d="M9.5 19v-6.5h2.5a1.75 1.75 0 0 1 0 3.5H9.5"/>',
  "save-midi": '<rect x="2.5" y="7" width="19" height="10" rx="1.5"/>' +
    '<path d="M8.2 7v6M12 7v6M15.8 7v6"/>',
  "save-audio": '<path d="M4 9.5h3.5L12 5.5v13L7.5 14.5H4z"/>' +
    '<path d="M16 9.5a4 4 0 0 1 0 5"/><path d="M18.6 7a7.5 7.5 0 0 1 0 10"/>',

  /* Printing, and the page it goes on. */
  // A page with its lines set evenly down it, to the foot.
  "space-pages": '<rect x="4.5" y="3" width="15" height="18" rx="1.5"/>' +
    '<path d="M8 7h8M8 12h8M8 17h8"/>',
  "page-setup": '<rect x="4.5" y="3" width="15" height="18" rx="1.5"/>' +
    '<rect x="8" y="7" width="8" height="10" stroke-dasharray="2.5 2"/>',
  "print": '<path d="M7 9V3.5h10V9"/>' +
    '<path d="M7 17H5a2 2 0 0 1-2-2v-4a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2v4a2 2 0 0 1-2 2h-2"/>' +
    '<rect x="7" y="14" width="10" height="7"/>',
  "settings": '<path d="M4 7h10M18 7h2M4 17h2M10 17h10"/>' +
    '<circle cx="16" cy="7" r="2.3"/><circle cx="8" cy="17" r="2.3"/>',
  // A door with the way out marked, which is what closing a window is.
  "close": '<path d="M14 4H6a1 1 0 0 0-1 1v14a1 1 0 0 0 1 1h8"/>' +
    '<path d="M11 12h10"/><path d="M18 9l3 3-3 3"/>',

  /* Taking a mark off again. One picture for all of them, because they are
   * all the same act: there is no drawing of "no staccato" that is not a
   * drawing of a staccato with something done to it, and twelve of those
   * side by side would be twelve near-identical dots. The words say which
   * mark; this says the entry takes one away. */
  // One long line with a notehead on it: the staff this entry makes.
  "staff-name": '<path d="M3 9h18M3 12h18M3 15h18" opacity=".45"/>' +
    '<path d="M5 20l3.5-9 3.5 9M6.2 17h4.6"/>',
  "staff-lines": '<line x1="2" y1="12" x2="22" y2="12"/>' +
    '<circle cx="9" cy="12" r="2.6"/>' +
    '<line x1="11.5" y1="12" x2="11.5" y2="5"/>',
  "artic-none": REMOVE_MARK,
  "breath-none": REMOVE_MARK,
  "trill-none": REMOVE_MARK,
  "pedal-none": REMOVE_MARK,
  "arpeggio-none": REMOVE_MARK,
  "gliss-none": REMOVE_MARK,
  "grace-none": REMOVE_MARK,
  "review-none": REMOVE_MARK,
  "review-erase": REMOVE_MARK,
  "slur-none": REMOVE_MARK,
  "tie-none": REMOVE_MARK,
  "dyn-none": REMOVE_MARK,
  "hairpin-none": REMOVE_MARK,
  "octave-none": REMOVE_MARK,
  "tuplet-none": REMOVE_MARK,
  "tremolo-none": REMOVE_MARK,
  "repeat-none": REMOVE_MARK,
  "ending-none": REMOVE_MARK,
  "sign-none": REMOVE_MARK,
  "jump-none": REMOVE_MARK,
  // To Coda: the way on to the coda sign, an arrow with the circle it
  // reaches.
  "sign-tocoda": '<path d="M3.5 12h9"/><path d="M9.5 8.5 13 12l-3.5 3.5"/>' +
                 '<circle cx="18.5" cy="12" r="3.2"/>',
  "group-none": REMOVE_MARK,
  "fingering-off": REMOVE_MARK,
  "tab-none": REMOVE_MARK,

  /* Cross-staff writing. Two staves and a note that has gone from one to
   * the other, which is the whole of what the entry does; which way the
   * note went is which staff it is on. */
  "cross-below": '<path d="M3 5.5H21"/><path d="M3 8.5H21"/>' +
    '<path d="M3 18.5H21"/><path d="M3 21.5H21"/>' +
    '<circle cx="9" cy="15" r="2.6"/><path d="M11.6 15V7"/>',
  "cross-above": '<path d="M3 2.5H21"/><path d="M3 5.5H21"/>' +
    '<path d="M3 15.5H21"/><path d="M3 18.5H21"/>' +
    '<circle cx="9" cy="9" r="2.6"/><path d="M11.6 9V17"/>',
  "cross-own": REMOVE_MARK,
  // Two staves, a note on the upper and a rest on the lower, and the line
  // that joins them: the mark itself.
  "staff-line": '<path d="M3 2.5H21"/><path d="M3 5.5H21"/>' +
    '<path d="M3 15.5H21"/><path d="M3 18.5H21"/>' +
    '<circle cx="6.5" cy="8" r="2.4"/><path d="M9.5 10 15.5 14.5"/>' +
    '<path d="M17.5 12.5l2 1.5-1.8 3"/>',
  "staff-line-none": REMOVE_MARK,
  // A frame of film with the play mark in it.
  "save-video": '<rect x="2.5" y="5" width="19" height="14" rx="2"/>' +
    '<path d="M10 9.2v5.6l4.8-2.8z" fill="currentColor"/>',
  // An octave of a keyboard, two of its keys down.
  "play-keyboard": '<rect x="2.5" y="5" width="19" height="14" rx="1"/>' +
    '<path d="M6.3 5v14M10.1 5v14M13.9 5v14M17.7 5v14"/>' +
    '<rect x="5" y="5" width="2.6" height="8" fill="currentColor"/>' +
    '<rect x="8.8" y="5" width="2.6" height="8"/>' +
    '<rect x="16.4" y="5" width="2.6" height="8" fill="currentColor"/>',

  /* Playing the music in: the keyboard it is played on.
   *
   * Drawn rather than set from the font, because the font has no piano
   * keyboard in it — SMuFL's "keyboard" glyphs are the pedalling and
   * fingering marks written over one, not the thing itself. */
  // A note going in: a notehead with an arrow into it.
  "play-in": '<path d="M11 17a4 3 0 1 0 8 0a4 3 0 1 0-8 0"/><path d="M19 17V4"/>' +
    '<path d="M3 9h8"/><path d="M8 6l3 3-3 3"/>',
  // A record button: the circle, filled.
  "record-take": '<circle cx="12" cy="12" r="8"/><circle cx="12" cy="12" r="3.5" fill="currentColor"/>',
  // A record button with the microphone under it.
  "record-take-mic": '<circle cx="12" cy="9" r="6"/><circle cx="12" cy="9" r="2.5" fill="currentColor"/>' +
    '<path d="M12 15v5"/><path d="M8.5 20h7"/>',
  // A clock: when the microphone hears.
  "mic-timing": '<circle cx="12" cy="12" r="8.5"/><path d="M12 7.5V12l3 2"/>',
  // A microphone.
  "voice-input": '<rect x="9" y="3" width="6" height="11" rx="3"/>' +
    '<path d="M5.5 11a6.5 6.5 0 0 0 13 0"/><path d="M12 17.5V21"/><path d="M8.5 21h7"/>',
  "midi-input": '<rect x="2.5" y="7" width="19" height="10" rx="1.5"/>' +
    '<path d="M8.8 7V13"/><path d="M15.2 7V13"/>' +
    '<rect x="6.6" y="7" width="2.2" height="6"/>' +
    '<rect x="11" y="7" width="2.2" height="6"/>' +
    '<rect x="15.2" y="7" width="2.2" height="6"/>',

  /* The tab marks no font has a sign for.
   *
   * Each is the two notes it is about and the mark between them, because
   * that is what the mark means: a hammer-on is not something done to a
   * note, it is how you get from one note to the next. The pair of
   * hammer-on and pull-off, and of the two slides, are mirror images of
   * each other, which is the difference a guitarist reads them by. */
  "tab-hammer-on": '<circle cx="5.5" cy="18" r="2.2"/>' +
    '<circle cx="18.5" cy="12" r="2.2"/><path d="M5.5 14.8Q12 4.5 18.5 8.8"/>',
  "tab-pull-off": '<circle cx="5.5" cy="12" r="2.2"/>' +
    '<circle cx="18.5" cy="18" r="2.2"/><path d="M5.5 8.8Q12 4.5 18.5 14.8"/>',
  "tab-slide-up": '<circle cx="5" cy="18" r="2.2"/>' +
    '<circle cx="19" cy="9" r="2.2"/><path d="M8 16.1 16 10.9"/>',
  "tab-slide-down": '<circle cx="5" cy="9" r="2.2"/>' +
    '<circle cx="19" cy="18" r="2.2"/><path d="M8 10.9 16 16.1"/>',

  /* The two harmonics the font has no circle for. An artificial harmonic
   * is the diamond it is written with; a pinched one is the same note
   * with the pick biting into it, drawn as the rays coming off it. */
  "tab-artificial-harmonic": '<path d="M12 5 18 12 12 19 6 12Z"/>',
  "tab-pinch-harmonic": '<circle cx="12" cy="12" r="3.2"/>' +
    '<path d="M12 3.5V7"/><path d="M12 17V20.5"/>' +
    '<path d="M3.5 12H7"/><path d="M17 12H20.5"/>',

  /* Stems and beams, which are about how notes are joined rather than
   * about a mark written on one, so there is no glyph for them: a beam is
   * drawn between two stems and the font has stems and beams only as part
   * of whole notes. Two stems and what happens between them. */
  // Something taken off the page: a note, dashed.
  "hidden": '<circle cx="9" cy="16" r="3" stroke-dasharray="2 1.5"/>' +
    '<path d="M12 16V5" stroke-dasharray="2 1.5"/>',
  "stem-auto": '<circle cx="6" cy="16.5" r="2.6"/><path d="M8.6 16.5V5"/>' +
    '<circle cx="18" cy="7.5" r="2.6"/><path d="M15.4 7.5V19"/>',
  "beam-join": '<path d="M6 17V6.5M18 17V8.5"/><path d="M5 7.5l14-2v3l-14 2z"/>',
  "beam-break": '<path d="M6 17V6.5M18 17V8.5"/>' +
    '<path d="M5 7.5l4-.6v3l-4 .6z"/><path d="M15 6.1l4-.6v3l-4 .6z"/>',
  "beam-auto": '<path d="M6 17V6.5M18 17V8.5"/>' +
    '<path d="M5.5 7l13-1.9" stroke-dasharray="3 2.2"/>',

  /* A piano, from above: the white keys as uprights and the black ones in
     their two-and-three, which is the one shape everybody reads as a
     keyboard however small it is drawn. */
  "piano-mode": '<rect x="2.5" y="5.5" width="19" height="13" rx="1.5"/>' +
    '<path d="M7.25 5.5v13M12 5.5v13M16.75 5.5v13"/>' +
    '<rect x="5.9" y="5.5" width="2.7" height="7.5" fill="currentColor"/>' +
    '<rect x="15.4" y="5.5" width="2.7" height="7.5" fill="currentColor"/>' +
    '<rect x="10.65" y="5.5" width="2.7" height="7.5" fill="currentColor"/>',

  /* The letters as note names: a key with an A on it, and a note. */
  "letter-mode": '<rect x="2.5" y="5.5" width="12" height="13" rx="1.8"/>' +
    '<path d="M5.6 15.5l2.9-7 2.9 7M6.7 13h3.6"/>' +
    '<circle cx="18.2" cy="16.3" r="2" fill="currentColor"/>' +
    '<path d="M20.5 16.1V6.5"/>',

  /* Typing music instead of clicking it, and the line you type into. */
  "type-music": '<rect x="2.5" y="12.5" width="19" height="8" rx="1.8"/>' +
    '<path d="M6 15.5h.01M9.5 15.5h.01M13 15.5h.01M16.5 15.5h.01M8 18.5h8"/>' +
    '<circle cx="8.5" cy="7.5" r="2.2"/><path d="M10.7 7.5V2.5"/>',
  "console": '<rect x="2.5" y="4.5" width="19" height="15" rx="2"/>' +
    '<path d="M6.5 9.5 9.5 12l-3 2.5"/><path d="M12 15h5.5"/>',
  /* A speech bubble: the chat prompt is a conversation. */
  "chat-prompt": '<path d="M4 5.5h16v10H10l-4.5 4v-4H4z"/>' +
    '<path d="M8 9h8M8 12h5"/>',
  /* The score and the parts it is printed as. The score is a stack of
   * staves braced together; a part is one page with a staff on it; making
   * them is the score with the pages coming off it. */
  "show-score": '<path d="M4.5 4.5h15v15h-15z"/>' +
    '<path d="M7.5 8.5h8M7.5 12h8M7.5 15.5h8"/>',
  "show-part": '<path d="M6.5 3.5h11v17h-11z"/>' +
    '<path d="M9.5 9.5h5M9.5 13h5"/>',
  "part-setup": '<path d="M6.5 3.5h11v17h-11z"/>' +
    '<circle cx="12" cy="11.5" r="2.6"/>' +
    '<path d="M12 6.5v1.6M12 14.9v1.6M8.8 11.5h-1.1M16.3 11.5h-1.1"/>',
  "make-parts": '<path d="M3.5 4.5h11v11h-11z"/>' +
    '<path d="M6.5 8h5M6.5 11.5h5"/>' +
    '<path d="M10.5 18.5h10v-10"/><path d="M17.5 5.5 20.5 8.5 17.5 11.5"/>',
  /* One of the scripts in the plugins folder: a page with a few lines on it
   * and the arrow that runs it. Shared by every entry on the Scripts menu,
   * which is why it is keyed by the word in front of the colon — the
   * entries themselves are named after files nobody can draw in advance. */
  "plugin": '<path d="M5.5 3.5h8.5l4.5 4.5v12.5h-13z"/>' +
    '<path d="M14 3.5v5h4.5"/><path d="M8 12.5h5M8 15.5h3"/>' +
    '<polygon points="14,14.5 18,16.75 14,19"/>',
  "insert-text": '<path d="M5.5 7V5h13v2"/><path d="M12 5v14"/><path d="M9 19h6"/>',

  /* The bracket over the bars of a repeat, with the time through it covers.
   * The numbers are drawn rather than set, because at this size a digit
   * from a font is three pixels of stem and nothing else. */
  "ending-1": '<path d="M4 11V5.5h16"/><path d="M9.6 14.2 12 12.5V20"/>',
  "ending-2": '<path d="M4 11V5.5h16"/>' +
    '<path d="M9.3 14.4a2.5 2.5 0 1 1 4.5 1.7L9.3 20h5"/>',
  "ending-12": '<path d="M4 11V5.5h16"/><path d="M5 14.2 7 12.5V20"/>' +
    '<path d="M11.8 14.4a2.5 2.5 0 1 1 4.5 1.7L11.8 20h5"/>',
  // An ending whose times you choose: the bracket, and the numbers left open.
  "ending-other": '<path d="M4 11V5.5h16"/>' +
    '<circle cx="8" cy="17" r="1"/><circle cx="12" cy="17" r="1"/>' +
    '<circle cx="16" cy="17" r="1"/>',
  // A tuplet whose number you choose: the bracket, and the number left open.
  "tuplet-other": '<path d="M4 8.5V13M20 8.5V13"/><path d="M4 8.5h5.5M14.5 8.5H20"/>' +
    '<circle cx="9" cy="17.5" r="1"/><circle cx="12" cy="17.5" r="1"/>' +
    '<circle cx="15" cy="17.5" r="1"/>',

  /* Symbols drawn by hand, and the drawer they are kept in. */
  "symbol-palette": '<rect x="3" y="3.5" width="7.5" height="7.5" rx="1.5"/>' +
    '<rect x="13.5" y="3.5" width="7.5" height="7.5" rx="1.5"/>' +
    '<rect x="3" y="13" width="7.5" height="7.5" rx="1.5"/>' +
    '<rect x="13.5" y="13" width="7.5" height="7.5" rx="1.5"/>',
  // A circle drawn round something, with the pencil that drew it.
  "draw-on-score": '<path d="M3 13a7 5 0 1 0 14 0a7 5 0 1 0-14 0"/>' +
    '<path d="M20.5 3.5 14 10l-1.5.5.5-1.5L19.5 2.5z"/>',
  // A grid, and a ruler with its marks.
  "view-draw-grid": '<rect x="3.5" y="3.5" width="17" height="17" rx="1.5"/>' +
    '<path d="M9.2 3.5v17M14.8 3.5v17M3.5 9.2h17M3.5 14.8h17"/>',
  "view-rulers": '<rect x="2.5" y="8" width="19" height="8" rx="1"/>' +
    '<path d="M6 8v3M9.5 8v4.5M13 8v3M16.5 8v4.5"/>',
  "draw-symbol": '<path d="M19.5 4.5a2.1 2.1 0 0 1 0 3L9 18l-4 1 1-4L16.5 4.5a2.1 2.1 0 0 1 3 0z"/>' +
    '<path d="M14.5 6.5 17.5 9.5"/>',
  "import-symbols": '<path d="M4 15v3a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-3"/>' +
    '<path d="M12 3.5v11"/><path d="M8 10.5l4 4 4-4"/>',
  "export-symbols": '<path d="M4 15v3a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-3"/>' +
    '<path d="M12 14.5v-11"/><path d="M8 7.5l4-4 4 4"/>',

  /* What belongs to the whole score. */
  "score-setup": '<path d="M7 5.5h14M7 9.5h14M7 14.5h14M7 18.5h14"/>' +
    '<path d="M4 4.5v15"/><path d="M4 4.5c0-1 .8-1.6 1.8-1.6"/>' +
    '<path d="M4 19.5c0 1 .8 1.6 1.8 1.6"/>',
  // The short bar a piece can begin on, and the first full bar after it.
  "set-pickup": '<path d="M2.5 5.5v13M9.5 5.5v13M21.5 5.5v13"/>' +
    '<circle cx="5.3" cy="14.5" r="2"/><path d="M7.3 14.5V8"/>',
  "score-options": '<path d="M13.5 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8.5z"/>' +
    '<path d="M13.5 3v5.5H19"/><path d="M7.5 13.5h9M7.5 17.5h9"/>' +
    '<circle cx="10.5" cy="13.5" r="1.5"/><circle cx="13.5" cy="17.5" r="1.5"/>',
  "parameters": '<circle cx="12" cy="12" r="3.2"/>' +
    '<path d="M12 3v2.5M12 18.5V21M3 12h2.5M18.5 12H21M5.6 5.6l1.8 1.8M16.6 16.6l1.8 1.8M18.4 5.6l-1.8 1.8M7.4 16.6l-1.8 1.8"/>',

  /* Staves: the five lines, and what the entry does to them. */
  "add-staff": '<path d="M3 7h12M3 10h12M3 13h12M3 16h12M3 19h12" opacity=".7"/>' +
    '<path d="M19 4v7M15.5 7.5h7"/>',
  "remove-staff": '<path d="M3 7h12M3 10h12M3 13h12M3 16h12M3 19h12" opacity=".7"/>' +
    '<path d="M15.5 7.5h7"/>',
  "hide-staff": '<path d="M3 7h12M3 10h12M3 13h12M3 16h12M3 19h12" opacity=".7"/>' +
    '<path d="M15 4.5 22 20"/>',
  "show-all-staves": '<path d="M2.5 6h11M2.5 9h11M2.5 12h11M2.5 15h11M2.5 18h11" opacity=".7"/>' +
    '<path d="M13.5 17c2.2-3.4 6.3-3.4 8.5 0-2.2 3.4-6.3 3.4-8.5 0z"/>' +
    '<circle cx="17.7" cy="17" r="1.1"/>',
  "staff-up": '<path d="M3 10h12M3 13h12M3 16h12M3 19h12" opacity=".7"/>' +
    '<path d="M19 20V5"/><path d="M15.5 8.5 19 5l3.5 3.5"/>',
  "staff-down": '<path d="M3 5h12M3 8h12M3 11h12M3 14h12" opacity=".7"/>' +
    '<path d="M19 4v15"/><path d="M15.5 15.5 19 19l3.5-3.5"/>',
  /* A rehearsal mark and a chord symbol: the two things written over a
   * staff that are letters rather than signs.
   *
   * Neither is in the music font, which carries the coda, the segno and
   * the chord qualities but not the letters they are written beside — so
   * the font table had a coda standing for the rehearsal mark and a bare
   * major-seventh triangle standing for a chord symbol, and neither says
   * what the entry does. Drawn, they can be what they are. */
  "insert-marker": '<rect x="3.5" y="4.5" width="17" height="15" rx="1.5"/>' +
    '<path d="M8 16.3 12 7.7l4 8.6"/><path d="M9.4 13.4h5.2"/>',
  // The same boxed letter, with the next one of the sequence behind it:
  // this entry is about what they are all called, not about one of them.
  "marker-style": '<rect x="2.5" y="7.5" width="12" height="11" rx="1.5"/>' +
    '<path d="M5.6 15.8 8.5 9.5l2.9 6.3"/><path d="M6.6 13.7h3.8"/>' +
    '<rect x="15.5" y="5.5" width="6" height="6" rx="1" opacity=".5"/>',
  // A letter and the figure beside it, which is the shape of every chord
  // symbol ever written and belongs to nothing else.
  "insert-chord": '<path d="M13.8 8.6a6 6 0 1 0 0 7.4"/>' +
    '<path d="M16.4 5.2h5l-3.2 6.4"/>',
  // The chord symbol and a sound coming from it: chords that are heard.
  "chord-sound": '<path d="M11.8 7a4 4 0 1 0 0 5"/><path d="M14 5h4l-2.4 4.8"/>' +
    '<path d="M5 18c2-2 4 2 6 0s4 2 6 0" opacity=".7"/>',
  // The chord symbol over a staff's lines: chords that belong to a staff.
  "chord-staff": '<path d="M11.8 5a4 4 0 1 0 0 5"/><path d="M14 3h4l-2.4 4.8"/>' +
    '<path d="M3 14h18M3 17h18M3 20h18" opacity=".7"/>',

  // The instrument itself: a tube, its keys and the bell on the end.
  //
  // Not a clef, which is what this was. A clef is a thing written on a
  // staff and there are entries about writing one, so a treble clef here
  // read as "set the clef" or, next to the key signature entry, as the
  // key — which is the one place beside a key signature a sharp sign
  // must not be mistaken for.
  "set-instrument": '<path d="M3.2 10.3h11.3v3.4H3.2a1.7 1.7 0 0 1 0-3.4z"/>' +
    '<path d="M14.5 8 21.5 4.5v15L14.5 16z"/>' +
    '<path d="M6.6 10.3V7M9.8 10.3V7M13 10.3V7"/>',

  // The same instrument and a flat after it: the instrument in B flat.
  // Smaller than the one above, or the two entries are one picture.
  "instrument-key": '<path d="M2.8 10.6h5.7v2.8H2.8a1.4 1.4 0 0 1 0-2.8z"/>' +
    '<path d="M8.5 9.2 13 6.8v10.4l-4.5-2.4z"/>' +
    '<path d="M17 4v15.5"/>' +
    '<path d="M17 13.4c2.2-2.2 5.2-1 4.2 1.6-.7 1.8-2.7 3-4.2 4.5"/>',

  // A first score: a page with its first note on it and a star, for new.
  "find-command": '<circle cx="10.5" cy="10.5" r="5.5"/><path d="M14.6 14.6L20 20"/>',
  "first-score": '<path d="M5 3.5h9.5L19 8v12.5H5z"/><path d="M14.5 3.5V8H19" opacity=".6"/>' +
    '<circle cx="10.3" cy="16.2" r="1.8" fill="currentColor" stroke="none"/>' +
    '<path d="M12.2 16.2V10.5"/>',

  // Words under the staff, which is where lyrics go.
  "set-lyrics": '<path d="M3 4.5h18M3 7.5h18M3 10.5h18" opacity=".7"/>' +
    '<path d="M3.5 16h5M10 16h1.5M13 16h7.5"/><path d="M3.5 20h9"/>',

  /* Looking at the page rather than changing it. */
  "mode-strip": '<rect x="2" y="8" width="20" height="8" rx="1.5"/>' +
    '<path d="M7 8v8M12 8v8M17 8v8" opacity=".6"/>',
  "mode-page": '<rect x="3" y="3.5" width="8" height="17" rx="1.5"/>' +
    '<rect x="13" y="3.5" width="8" height="17" rx="1.5"/>',
  "show-all-tunes": '<path d="M4 6.5h16M4 12h16M4 17.5h16"/>' +
    '<circle cx="2" cy="6.5" r=".9"/><circle cx="2" cy="12" r=".9"/>' +
    '<circle cx="2" cy="17.5" r=".9"/>',
  "fullscreen": '<path d="M3.5 9V4.5a1 1 0 0 1 1-1H9"/><path d="M15 3.5h4.5a1 1 0 0 1 1 1V9"/>' +
    '<path d="M20.5 15v4.5a1 1 0 0 1-1 1H15"/><path d="M9 20.5H4.5a1 1 0 0 1-1-1V15"/>',
  "zoom-in": '<circle cx="10.5" cy="10.5" r="6.5"/><path d="M15.3 15.3 21 21"/>' +
    '<path d="M10.5 7.5v6M7.5 10.5h6"/>',
  "zoom-out": '<circle cx="10.5" cy="10.5" r="6.5"/><path d="M15.3 15.3 21 21"/>' +
    '<path d="M7.5 10.5h6"/>',
  "zoom-reset": '<circle cx="10.5" cy="10.5" r="6.5"/><path d="M15.3 15.3 21 21"/>' +
    '<path d="M8.6 9.3 10.5 8v5.5"/>',
  // A number written over a bar, which is what the entry decides the
  // printing of.
  "set-numbering": '<path d="M4 13h16M4 17h16M4 21h16" opacity=".6"/>' +
    '<path d="M4 13V21M12 13v8M20 13v8" opacity=".6"/>' +
    '<path d="M5.4 4.4 7 3.2V10"/>' +
    '<path d="M12.6 4.6a2.3 2.3 0 1 1 4.1 1.6L12.6 10h4.6"/>',

  // Lines of music, and where one is cut off from the next: two staves
  // with the break between them marked.
  "set-systems": '<path d="M3 4.5h18M3 8h18" opacity=".6"/>' +
    '<path d="M3 16h18M3 19.5h18" opacity=".6"/>' +
    '<path d="M3 12h5M16 12h5"/><path d="M11.5 9.5 13 12l-1.5 2.5"/>',

  // A magnifier over words, which is what is being searched: a score's
  // writing and not its notes.
  "find-text": '<path d="M3 5.5h9M3 9.5h7"/>' +
    '<circle cx="14" cy="14" r="5"/><path d="M17.8 17.8 21.5 21.5"/>',

  // A bar, ticked, questioned or crossed: the three review marks. And
  // bars side by side for showing them, and three swatches for their
  // colours.
  "review-good": '<rect x="3.5" y="5" width="17" height="14" rx="2"/>' +
    '<path d="M8 12.5l3 3 5.5-6"/>',
  "review-check": '<rect x="3.5" y="5" width="17" height="14" rx="2"/>' +
    '<path d="M10 10a2 2 0 1 1 2.6 1.9c-.4.2-.6.5-.6 1v.6"/><path d="M12 15.6v.2"/>',
  "review-fix": '<rect x="3.5" y="5" width="17" height="14" rx="2"/>' +
    '<path d="M9 9l6 6M15 9l-6 6"/>',
  "view-review": '<rect x="3.5" y="5" width="17" height="14" rx="2"/>' +
    '<path d="M9.2 5v14M14.8 5v14"/>',
  "review-colours": '<circle cx="8" cy="9" r="3"/><circle cx="16" cy="9" r="3"/>' +
    '<circle cx="12" cy="16" r="3"/>',

  // A label, which is what a staff name is.
  "view-names": '<path d="M3 8.5a2 2 0 0 1 2-2h8l6 5.5-6 5.5H5a2 2 0 0 1-2-2z"/>' +
    '<circle cx="7" cy="12" r="1.1"/>',
  "view-numbers": '<rect x="3.5" y="6" width="17" height="12" rx="2"/>' +
    '<path d="M7.6 10.2 9.2 9v6"/><path d="M12.6 10.6a2 2 0 1 1 3.6 1.4L12.6 15h4"/>',
  // A tuning fork: concert pitch is the pitch a tuner sounds, not the one
  // the player reads.
  "view-concert": '<path d="M8 3.5v7a4 4 0 0 0 8 0v-7"/><path d="M12 14.5V21"/>' +
    '<path d="M9.5 21h5"/>',

  /* Playing. */
  "play": '<path d="M7 4.5 19.5 12 7 19.5z"/>',
  "play-from-start": '<path d="M9.5 4.5 21 12 9.5 19.5z"/><path d="M4.5 4.5v15"/>',
  "stop": '<rect x="5.5" y="5.5" width="13" height="13" rx="1.5"/>',
  "playback-sound": '<path d="M3.5 9.5H7L11.5 5.5v13L7 14.5H3.5z"/>' +
    '<path d="M15.5 9.5a4 4 0 0 1 0 5"/><path d="M18.2 7a7.5 7.5 0 0 1 0 10"/>',
  // A clock, because what is being set is a length of time, and a speaker
  // here would be the entry above it with a decoration.
  "sound-delay": '<circle cx="12" cy="12" r="8"/>' +
    '<path d="M12 7.5V12l3 2"/>',

  /* Looking at what the music is made of. */
  "range": '<path d="M4 5.5h16M4 18.5h16" opacity=".7"/><path d="M12 7.5v9"/>' +
    '<path d="M9 10.5 12 7.5l3 3"/><path d="M9 13.5 12 16.5l3-3"/>',
  "keymap": '<rect x="3" y="4.5" width="18" height="15" rx="2"/>' +
    '<path d="M9 4.5v15M15 4.5v15M3 9.5h18M3 14.5h18" opacity=".7"/>',
  "scoremap": '<rect x="2.5" y="6" width="19" height="12" rx="1.5"/>' +
    '<path d="M5 9.5h14M5 12h9M5 14.5h11" opacity=".7"/>' +
    '<rect x="3.8" y="8.2" width="7" height="7.5" rx="1"/>',
  // Two lines of music on one staff, which is what a voice is: the stems
  // tell them apart, so the stems are the picture.
  "voices": '<circle cx="6.5" cy="8" r="2.4"/><path d="M8.9 8V3"/>' +
    '<circle cx="16" cy="16" r="2.4"/><path d="M13.6 16v5"/>',
  "spacing": '<path d="M5 4.5v15M19 4.5v15"/><path d="M8 12h8"/>' +
    '<path d="M11 9 8 12l3 3"/><path d="M13 9l3 3-3 3"/>',
  // A singing voice: a mouth open on a note, and the sound coming out.
  "singing-voices": '<circle cx="9" cy="12" r="5.2"/>' +
    '<circle cx="9" cy="13.4" r="2.2" fill="currentColor"/>' +
    '<path d="M17 8.5c1.2 1 1.9 2.2 1.9 3.5s-.7 2.5-1.9 3.5"/>' +
    '<path d="M19.6 6.2c1.9 1.6 2.9 3.6 2.9 5.8s-1 4.2-2.9 5.8"/>',
  // The playing plan: steps down the side, and who plays in each — a
  // filled box where a staff plays and an empty one where it is silent.
  "playing-plan": '<rect x="3.5" y="4" width="4" height="4" rx=".8" fill="currentColor"/>' +
    '<rect x="10" y="4" width="4" height="4" rx=".8" fill="currentColor"/>' +
    '<rect x="16.5" y="4" width="4" height="4" rx=".8"/>' +
    '<rect x="3.5" y="10" width="4" height="4" rx=".8"/>' +
    '<rect x="10" y="10" width="4" height="4" rx=".8"/>' +
    '<rect x="16.5" y="10" width="4" height="4" rx=".8" fill="currentColor"/>' +
    '<rect x="3.5" y="16" width="4" height="4" rx=".8" fill="currentColor"/>' +
    '<rect x="10" y="16" width="4" height="4" rx=".8"/>' +
    '<rect x="16.5" y="16" width="4" height="4" rx=".8" fill="currentColor"/>',
  // Following it: the same rows, and the arrow of Play running down them.
  "plan-follow": '<path d="M4 6h9M4 12h9M4 18h9"/>' +
    '<path d="M16.5 8.5 21 12l-4.5 3.5z" fill="currentColor"/>',
  // A scale: noteheads going up a step at a time, and coming back down.
  "practice-scales": '<circle cx="4" cy="17" r="1.6"/><circle cx="8" cy="13.5" r="1.6"/>' +
    '<circle cx="12" cy="10" r="1.6"/><circle cx="16" cy="13.5" r="1.6"/>' +
    '<circle cx="20" cy="17" r="1.6"/><path d="M3 20.5h18" opacity=".7"/>',
  "melody": '<path d="M3.5 17 8 12.5l4 2.5 8.5-8"/>' +
    '<circle cx="3.5" cy="17" r="1.3"/><circle cx="8" cy="12.5" r="1.3"/>' +
    '<circle cx="12" cy="15" r="1.3"/><circle cx="20.5" cy="7" r="1.3"/>',

  /* Help. */
  "shortcuts": '<rect x="2" y="6" width="20" height="12" rx="2"/>' +
    '<path d="M6 10h.01M10 10h.01M14 10h.01M18 10h.01M7.5 14h9"/>',
  "typing-help": '<circle cx="12" cy="12" r="9"/>' +
    '<path d="M9.4 9.6a2.7 2.7 0 1 1 3.4 3.2V15"/><path d="M12.8 18h.01"/>',
  "report-bug": '<rect x="8" y="7.5" width="8" height="11" rx="4"/>' +
    '<path d="M9.5 6 8 4M14.5 6 16 4"/>' +
    '<path d="M8 10.5H4.5M8 15H4.5M16 10.5h3.5M16 15h3.5"/>',
  "import-log": '<path d="M4 5.5h10M4 9.5h10M4 13.5h6"/>' +
    '<path d="M16.3 11.2 21.4 19.6a1 1 0 0 1-.9 1.4h-10a1 1 0 0 1-.9-1.4l5.1-8.4a1 1 0 0 1 1.6 0z"/>' +
    '<path d="M15.5 15v2.2M15.5 19h.01"/>',
  "about": '<circle cx="12" cy="12" r="9"/><path d="M12 11v5.5"/><path d="M12 7.8h.01"/>',
};

// menuDrawing wraps one of those in the square it is drawn in.
function menuDrawing(body) {
  return '<svg viewBox="0 0 24 24" width="24" height="23" fill="none" ' +
    'stroke="currentColor" stroke-width="2" stroke-linecap="round" ' +
    'stroke-linejoin="round">' + body + "</svg>";
}

// typeNote reads one token as a note, and says nothing for anything else.
//
// A letter a–g, any number of accidentals, and an octave. The accidentals
// are # or s for sharp, b for flat, x for a double sharp and n for a
// natural; a natural is worth having because in D major a bare f is the
// key's F sharp and "fn" is the F the writer meant.
function typeNote(token) {
  const m = /^([a-gA-G])([#sbxnSBXN]*)(-?\d+)?$/.exec(token);
  if (!m) return null;
  // An octave is one digit, from the sub-contra octave to the top of the
  // piano. Two of them is a length that was meant to be a new length and
  // was read as an octave instead, because inside a run the digits after a
  // note are its octave — "8a4b16cd" is A4 and then a B in octave sixteen.
  // Saying so is better than handing the server a note nobody can play.
  if (m[3] !== undefined) {
    const oct = Number(m[3]);
    if (!Number.isInteger(oct) || oct < -1 || oct > 9) return null;
  }
  // "b" on its own is the note B; "bb" is B flat. The letter is the first
  // character and everything after it is an accidental, which is what makes
  // that work without a special case.
  return { pitch: m[1] + (m[2] || "") + (m[3] || "") };
}

// typeBars are the barlines a bar can be ended with, written the way they
// are written everywhere music is typed: a plain | goes on to the next bar
// and leaves its barline alone, and these say what that barline is.
//
// ABC has spelled them this way since the 1990s and so does everyone who
// copied it, so there is nothing here to learn.
const typeBars = {
  "|": "",
  "||": "double",
  "|:": "repeat-start",
  ":|": "repeat-end",
  "|]": "final",
};

// typeLengths maps the numbers everybody already writes to the names the
// editor uses.
const typeLengths = {
  1: "whole", 2: "half", 4: "quarter", 8: "eighth",
  16: "sixteenth", 32: "32nd", 64: "64th",
};

// typeMarks are the words that turn a mark on for everything typed after
// them, rather than doing something once.
//
// "tie 8 a b d e f" ties the whole run: a tie is a thing a phrase has, not a
// thing you do to one note, and a typed phrase is where you say so. They
// work the way a note length works — on until you say otherwise — and the
// same word again turns the mark off, which is how NoteWriter's command line
// behaved and the only rule simple enough not to need remembering.
const typeMarks = {
  tie: { kind: "tie" },
  slur: { kind: "slur" },
  staccato: { kind: "articulation", name: "staccato" },
  stacc: { kind: "articulation", name: "staccato" },
  tenuto: { kind: "articulation", name: "tenuto" },
  ten: { kind: "articulation", name: "tenuto" },
  accent: { kind: "articulation", name: "accent" },
  marcato: { kind: "articulation", name: "marcato" },
  fermata: { kind: "articulation", name: "fermata" },
};

// splitRun breaks a run of notes written without spaces into its pieces.
//
// "8abcdef" is six notes, and typing six spaces to say so is six keystrokes
// nobody should have to make: a scale is one gesture in the hand and ought
// to be one in the typing. Spaces are then only needed where a word begins.
//
// The one thing a run cannot have is b for a flat. In "8abcdef" the b is the
// note B, and it has to be, or the commonest thing anybody types comes out
// as A flat followed by five notes. So inside a run a flat is written _ —
// "a_" is A flat, the way ABC notation has spelled it since the 1990s. A
// note standing on its own as a whole token still takes b, because "bb4" is
// how everybody writes B flat and a token with one note in it cannot be
// misread.
function splitRun(token) {
  const out = [];
  let i = 0;
  while (i < token.length) {
    const c = token[i];
    if (c >= "0" && c <= "9") {
      let n = "";
      while (i < token.length && token[i] >= "0" && token[i] <= "9") n += token[i++];
      while (i < token.length && token[i] === ".") n += token[i++];
      out.push(n);
      continue;
    }
    const letter = c.toLowerCase();
    if (letter >= "a" && letter <= "g") {
      let note = c;
      i++;
      // Accidentals, and no b among them: in a run the b is the note.
      while (i < token.length && "#sSxXnN_".includes(token[i])) {
        note += token[i] === "_" ? "b" : token[i];
        i++;
      }
      // Then an octave, where one is given.
      while (i < token.length && token[i] >= "0" && token[i] <= "9") note += token[i++];
      out.push(note);
      continue;
    }
    // A barline, which may be one character or two: "|:" and ":|" and "||"
    // are each one thing, and reading them a character at a time would turn
    // a close repeat into a bar of nothing followed by a new bar.
    if (c === "|" || c === ":") {
      const two = token.slice(i, i + 2);
      if (typeBars[two] !== undefined) {
        out.push(two);
        i += 2;
        continue;
      }
      if (typeBars[c] === undefined) return null; // a lone colon is not music
      out.push(c);
      i++;
      continue;
    }
    if (c === "r" || c === "R") {
      out.push(c);
      i++;
      continue;
    }
    // A chord, taken whole: what is between the brackets is one sound and
    // is read as a chord, not as the run of separate notes its letters
    // would otherwise be. An unclosed bracket is handed on as it stands,
    // so that the reading of it can say what is missing.
    if (c === "[") {
      const close = token.indexOf("]", i);
      out.push(close < 0 ? token.slice(i) : token.slice(i, close + 1));
      i = close < 0 ? token.length : close + 1;
      continue;
    }
    return null; // not a run of music, so it is something else entirely
  }
  return out.length ? out : null;
}

// typeChord reads one token as a chord, and says what is wrong with it when
// it is not one.
//
// The noteheads go in brackets with nothing between them — "[ceg]" — which
// is how ABC notation has written a chord since the 1990s and so how
// everybody who types music already writes one. Inside the brackets the
// pieces are read by the same reader a run of notes uses, so b is the note
// B and _ is the flat there exactly as it is outside them.
//
// The length is not in the brackets. It goes in front, where a note's
// length goes and where it is already sticky — "4 [ceg]" — because a chord
// is one sound and a sound has one length.
function typeChord(token) {
  if (!token.startsWith("[")) {
    return { error: `${token} is not a chord — a chord is written [ceg]` };
  }
  // The brackets have to close, and nothing may come between them but the
  // notes: a line is split at its spaces before any of it is read, so
  // "[c e g]" arrives here as three pieces and the first of them is this.
  if (!token.endsWith("]")) {
    return {
      error: `${token} is not a chord — a chord is written [ceg], ` +
        `with no spaces inside the brackets`,
    };
  }
  const inner = token.slice(1, -1);
  if (!inner) return { error: "a chord needs some notes in it: [ceg]" };
  const pieces = splitRun(inner);
  if (!pieces) {
    return { error: `${token} is not a chord — a chord is written [ceg]` };
  }
  const pitches = [];
  for (const piece of pieces) {
    const note = typeNote(piece);
    if (!note) {
      if (/^\d/.test(piece)) {
        return {
          error: `a chord is one length, and the length goes in front of ` +
            `it: 4 ${token}`,
        };
      }
      return { error: `${piece} is not a note, so it cannot be in a chord` };
    }
    pitches.push(note.pitch);
  }
  return { pitches };
}

// parseTyping turns a typed line into the things to do, in order.
//
// It reads the whole line before anything is written, so a line with a
// mistake in it writes nothing: half a phrase, with the editor stopped
// somewhere in the middle of it, is worse than being told what the mistake
// was.
function parseTyping(line) {
  const out = [];
  let dur = null, dots = 0;

  // Each word, and then each word broken into its pieces where it is a run
  // of notes written without spaces. A word that names a mark or a command
  // is left whole: "tie" is a word and not T, I and the note E.
  //
  // Which word each piece came out of is kept with it. The spacing of a
  // typed line is the only phrasing it can carry, so it is read as one:
  // notes written together are beamed together and a space breaks the
  // beam. See applyTypedBeams.
  const words = [];
  let wordNo = 0;
  for (const raw of String(line).trim().split(/\s+/)) {
    if (!raw) continue;
    wordNo++;
    const push = (t) => words.push({ t, g: wordNo });
    const word = raw.toLowerCase();
    if (typeMarks[word] || typeNote(raw) || /^[+\u2212-]/.test(raw) ||
        /^\d+\.*$/.test(raw) || typeBars[raw] !== undefined) {
      push(raw);
      continue;
    }
    const run = splitRun(raw);
    if (run) {
      run.forEach(push);
      continue;
    }
    push(raw);
  }

  for (const { t: token, g: group } of words) {

    if (typeBars[token] !== undefined) {
      out.push({ kind: "bar", barline: typeBars[token] });
      continue;
    }
    // A length, with any dots on it. Sticky: it stands until another is
    // given, the way holding a note value does.
    let m = /^(\d+)(\.*)$/.exec(token);
    if (m) {
      const name = typeLengths[Number(m[1])];
      if (!name) {
        return { error: `${m[1]} is not a note length — try 1, 2, 4, 8, 16 or 32` };
      }
      dur = name;
      dots = m[2].length;
      continue;
    }
    // An interval from the note before. Signed, always: a bare number is a
    // length, and a melody said out loud is "up a third" rather than "three".
    m = /^([+−-])(\d+)$/.exec(token);
    if (m) {
      const n = Number(m[2]);
      if (n < 1 || n > 24) {
        return { error: `${token} is further than an interval goes` };
      }
      out.push({ kind: "note", interval: (m[1] === "+" ? n : -n), dur, dots, group });
      continue;
    }
    if (/^[rR]$/.test(token)) {
      out.push({ kind: "rest", dur, dots });
      continue;
    }
    // A chord. Anything with a bracket in it is meant as one, so a bracket
    // out of place is answered as the chord it was trying to be rather than
    // falling through to the end of this and being read as a command.
    if (token.includes("[") || token.includes("]")) {
      const chord = typeChord(token);
      if (chord.error) return { error: chord.error };
      out.push({ kind: "chord", pitches: chord.pitches, dur, dots, group });
      continue;
    }
    const note = typeNote(token);
    if (note) {
      out.push({ kind: "note", pitch: note.pitch, dur, dots, group });
      continue;
    }
    // A note with an impossible octave is a length somebody meant to
    // change in the middle of a run, where there is no room to say it.
    if (/^[a-gA-G][#sbxnSBXN]*\d\d/.test(token)) {
      return {
        error: `${token} is not a note — a length inside a run of notes ` +
          `needs a space in front of it`,
      };
    }
    const word = token.toLowerCase();
    if (typeMarks[word]) {
      out.push({ kind: "mark", mark: word });
      continue;
    }
    // Not music and not a mark, so it is a command — which is the other
    // half of what NoteWriter's command line was for, and how anything
    // without a key of its own is reached.
    out.push({ kind: "command", name: word });
  }
  if (out.length > typeBudget) {
    return { error: `that is ${out.length} things at once; ${typeBudget} is the most` };
  }
  return { steps: out };
}

// runTyping writes what a line says, as one thing to undo.
//
// One thing, because a phrase somebody typed is one thought: taking back
// "4 c d e f" should take back the phrase and not the f. The editor already
// has the bracket for that, and the console will use the same one.
// abcPrefix is the word that hands the rest of the line to ABC.
//
// A word rather than a punctuation mark, because the line already uses most
// of the punctuation for music and "abc" is what the notation is called. It
// cannot be mistaken for the music that follows it either: the editor's own
// shorthand has no bare word "abc" in it — a run of those three notes is
// written with a length in front, "8abc", and that is not this.
const abcPrefix = /^abc\s+/i;

// runABC writes a line of ABC notation in at the cursor.
//
// The reading is done by the same parser that opens an .abc file, so a
// phrase types the way a file reads — chords, ties, slurs, broken rhythms
// and all — and there is no second, poorer ABC in the editor to keep in
// step with the first.
async function runABC(text) {
  const sel = state.selection;
  if (!sel) {
    status("Put the cursor in a bar first");
    return false;
  }
  const p = new URLSearchParams({
    part: String(sel.part),
    measure: String(sel.measure),
    at: String(sel.at),
  });
  withVoice(p, sel.voice);
  // One thing to undo, like any other typed line: a phrase somebody typed
  // is one thought.
  await fetch("/api/script/begin", { method: "POST" });
  let res = null;
  try {
    res = await fetch("/api/abc?" + p.toString(), {
      method: "POST",
      headers: { "Content-Type": "text/plain" },
      body: text,
    });
  } finally {
    await fetch("/api/script/end?changed=" + (res && res.ok ? "1" : "0"),
                { method: "POST" });
  }
  if (!res || !res.ok) {
    status(res ? (await res.text()).trim() : "could not write that");
    return false;
  }
  const d = await res.json().catch(() => null);
  if (d) {
    // The cursor walks on to the end of what was written, so a second line
    // carries on from the first.
    state.selection = {
      ...sel, measure: d.measure, at: d.at, ref: null, replace: false,
    };
  }
  await refreshScore();
  markSelection();
  const n = d ? d.wrote : 0;
  const trouble = d && d.trouble ? ` (${d.trouble})` : "";
  status(`Wrote ${n} thing${n === 1 ? "" : "s"} from ABC${trouble}`);
  return true;
}

// fromScript is true when the line came from the console rather than from
// somebody typing it, which changes one thing: a bare word in a typed line
// is a command, and a script may not run every command a person may.
async function runTyping(line, fromScript) {
  // "abc" and a space hands the rest of the line to ABC notation. The
  // editor's own shorthand stays what a bare line is read as, because it is
  // the shorter of the two and the one the hint under the box describes.
  const asABC = abcPrefix.exec(String(line));
  if (asABC) {
    return runABC(String(line).slice(asABC[0].length));
  }
  const read = parseTyping(line);
  if (read.error) {
    status(read.error);
    return false;
  }
  if (!read.steps.length) return false;
  const sel = state.selection;
  if (!sel) {
    status("Put the cursor in a bar first");
    return false;
  }

  await fetch("/api/script/begin", { method: "POST" });
  let wrote = 0, failed = "";
  // Which marks are on, and where every note written under them landed.
  // The marks are put on afterwards rather than as each note is written: a
  // tie joins a note to the one after it, and the one after it does not
  // exist yet.
  const on = {};
  const written = [];
  try {
    for (const step of read.steps) {
      if (step.kind === "mark") {
        on[step.mark] = !on[step.mark];
        continue;
      }
      if (step.kind === "command") {
        const cmd = commandNamed(step.name);
        if (!cmd) {
          failed = `there is no ${step.name}`;
          break;
        }
        if (fromScript) {
          const why = scriptRefusal(cmd);
          if (why) {
            failed = why;
            break;
          }
        }
        await cmd.run();
        wrote++;
        continue;
      }
      if (step.kind === "bar") {
        // The barline belongs to the bar being finished, so it is written
        // before the cursor moves on.
        if (step.barline) {
          const why = await typeBarline(step.barline);
          if (why) {
            failed = why;
            break;
          }
          wrote++;
        }
        await nextBarForTyping();
        continue;
      }
      const where = await typeOne(step);
      if (where.error) {
        failed = where.error;
        break;
      }
      if (step.kind !== "rest") {
        written.push({
          at: where.at,
          marks: Object.keys(on).filter((k) => on[k]),
          // Which word it was typed in, and whether it is a length that
          // has a flag to join to the next one.
          group: step.group,
          beamed: beamedLengths.has(step.dur || state.tool.duration),
        });
      }
      wrote++;
    }
    if (!failed) {
      const why = await applyTypedMarks(written);
      if (why) failed = why;
    }
    if (!failed) {
      const why = await applyTypedBeams(written);
      if (why) failed = why;
    }
  } finally {
    // Always closed, however it went. A batch left open would swallow
    // every edit after it into one undo that nobody asked for.
    await fetch("/api/script/end?changed=" + (wrote ? "1" : "0"),
                { method: "POST" });
  }

  await refreshScore();
  markSelection();
  if (failed) {
    status(wrote ? `Wrote ${wrote}, then stopped: ${failed}` : failed);
    return false;
  }
  status(`Wrote ${wrote} thing${wrote === 1 ? "" : "s"}`);
  return true;
}

// typeOne writes a single note, rest or chord where the cursor is, and says
// what went wrong if it could not.
async function typeOne(step) {
  const sel = state.selection;
  if (!sel) return { error: "the cursor is nowhere" };
  const p = new URLSearchParams({
    part: String(sel.part),
    measure: String(sel.measure),
    at: String(sel.at),
    kind: step.kind === "rest" ? "rest" : "note",
  });
  if (step.dur) p.set("dur", step.dur);
  else p.set("dur", state.tool.duration);
  if (step.dots) p.set("dots", String(step.dots));
  // A chord goes in as its bottom notehead, and the rest of them are added
  // to it: that is how the editor builds a chord, and the mouse does the
  // same thing by clicking in the column a second time.
  const pitch = step.kind === "chord" ? step.pitches[0] : step.pitch;
  if (pitch) p.set("pitch", pitch);
  if (step.drum) p.set("drum", String(step.drum));
  if (step.interval !== undefined) p.set("interval", String(step.interval));
  // A note with no pitch and no interval is one typed as a bare length,
  // which means "where the cursor is pointing" — the same as pressing the
  // key for it.
  if (!pitch && step.interval === undefined && step.kind !== "rest") {
    p.set("step", String(sel.step ?? 0));
  }

  withVoice(p);
  const res = await fetch("/api/insert?" + p.toString(), { method: "POST" });
  if (!res.ok) return { error: (await res.text()).trim() };
  const d = await res.json().catch(() => null);
  // The cursor walks on, so the next token lands after this one — which is
  // what makes a line of them a phrase rather than a pile.
  //
  // Where it actually landed, not where it was aimed: a bar that is full
  // sends what is written next into the bar after it, and a line typed into
  // a nearly full bar has to carry on in the next one rather than keep
  // trying to write into this one. The answer already gives the place after
  // the element, so it is taken as it is.
  // The pen says which line of the staff it went into, so that is the line
  // the cursor is in now and the line the rest of a chord is stacked on.
  // at counts the elements of one voice, so a cursor still claiming the
  // first voice names a different note in a bar that has two.
  const voice = state.voice;
  if (d && d.measure !== undefined) {
    state.selection = {
      ...sel, measure: d.measure, at: d.at, voice, ref: null, replace: false,
    };
    // Where the thing itself is, which is one before where the cursor now
    // stands: the answer gives the place after it.
    const at = selOf(sel.part, d.measure, d.at - 1, voice);
    if (step.kind === "chord") {
      const why = await typeNoteheads(sel.part, d.measure, d.at - 1,
                                      step.pitches.slice(1), voice);
      if (why) return { error: why };
    }
    return { at };
  }
  state.selection = { ...sel, at: sel.at + 1, voice, ref: null, replace: false };
  return { at: selOf(sel.part, sel.measure, sel.at - 1, voice) };
}

// typeNoteheads adds the rest of a chord's noteheads to the note just
// written, and says what went wrong if it could not.
//
// Each one is stacked just above the one before it, because a chord is read
// and written from the bottom up: "[ca]" is a sixth, and the nearest A to a
// C is the one below it. An octave written out is taken as it is written,
// so a chord wider than an octave is "[c4g4e5]".
async function typeNoteheads(part, measure, index, pitches, voice) {
  for (const pitch of pitches) {
    const p = new URLSearchParams({
      part: String(part),
      measure: String(measure),
      index: String(index),
      pitch,
      above: "1",
    });
    // The line the bottom notehead was written in, or the chord is built
    // on whatever shares that index in the voice above.
    withVoice(p, voice);
    const res = await fetch("/api/addpitch?" + p.toString(), { method: "POST" });
    if (!res.ok) return (await res.text()).trim();
  }
  return "";
}

// applyTypedMarks puts the sticky marks on the notes that were written
// under them.
//
// Afterwards, because a tie joins a note to the one after it and a slur
// goes from one note to another: neither can be said until both ends are
// on the page. A run of notes under one mark is one phrase, so a tie
// stops at the last of them — a tie with nothing after it is half a mark
// — and a slur arcs from the first to the last rather than note by note.
async function applyTypedMarks(written) {
  for (const mark of Object.keys(typeMarks)) {
    const what = typeMarks[mark];
    // Every unbroken run of notes carrying this mark.
    let i = 0;
    while (i < written.length) {
      if (!written[i].marks.includes(mark)) {
        i++;
        continue;
      }
      let j = i;
      while (j + 1 < written.length && written[j + 1].marks.includes(mark)) j++;
      const run = written.slice(i, j + 1).map((n) => n.at);
      i = j + 1;

      if (what.kind === "articulation") {
        const p = new URLSearchParams({
          articulation: what.name, sel: run.join(","),
        });
        const res = await fetch("/api/articulation?" + p, { method: "POST" });
        if (!res.ok) return (await res.text()).trim();
        continue;
      }
      if (run.length < 2) continue; // nothing to join to
      if (what.kind === "slur") {
        const res = await fetch(
          "/api/slur?slur=yes&sel=" + encodeURIComponent(run.join(",")),
          { method: "POST" });
        if (!res.ok) return (await res.text()).trim();
        continue;
      }
      // A tie is between neighbours, and the endpoint ties each note of a
      // selection to the one after it — so the last is left out, because
      // what it would tie to is outside the phrase.
      const res = await fetch(
        "/api/tie?tie=yes&sel=" + encodeURIComponent(run.join(",")),
        { method: "POST" });
      if (!res.ok) return (await res.text()).trim();
    }
  }
  return "";
}

// beamedLengths are the lengths that have a flag to join to the next note.
// A quarter note has none, so nothing a typed line says about it is a
// statement about beams.
const beamedLengths = new Set(["eighth", "sixteenth", "32nd", "64th"]);

// applyTypedBeams beams each run of notes written without spaces between
// them, and breaks the beam wherever there was a space.
//
// "32 abcd bcde" is two groups of four. The engraver cannot know that:
// left to itself it groups by beat, and eight thirty-seconds are one beat,
// so it writes them as one beam of eight. The spacing of a typed line is
// the only phrasing mark it has, and this is what reads it.
//
// A note standing alone between spaces is taken off the beam rather than
// left to the engraver, because the space either side of it is where the
// beam was asked to break. That is the same statement said twice and it
// has to be, or "8 a b c d" would come out as the two beamed pairs the
// beat says, which is the opposite of what was typed.
async function applyTypedBeams(written) {
  let i = 0;
  while (i < written.length) {
    let j = i;
    while (j + 1 < written.length && written[j + 1].group === written[i].group) j++;
    const run = written.slice(i, j + 1).filter((n) => n.beamed);
    i = j + 1;
    if (!run.length) continue;
    const p = new URLSearchParams({
      beam: run.length > 1 ? "join" : "none",
      sel: run.map((n) => n.at).join(","),
    });
    const res = await fetch("/api/beam?" + p.toString(), { method: "POST" });
    if (!res.ok) return (await res.text()).trim();
  }
  return "";
}

// typeBarline ends the bar the cursor is in with the barline named, and says
// what went wrong if it could not.
//
// Its own request rather than setBarline's, because that one redraws and
// talks to the status line: a typed line is one thought, drawn once when
// the whole of it has been written.
async function typeBarline(style) {
  const sel = state.selection;
  if (!sel) return "the cursor is nowhere";
  const p = new URLSearchParams({
    part: String(sel.part), measure: String(sel.measure), style,
  });
  const res = await fetch("/api/barline?" + p.toString(), { method: "POST" });
  if (!res.ok) return (await res.text()).trim();
  return "";
}

// nextBarForTyping moves the cursor to the start of the next bar, making
// one where the music has run out.
async function nextBarForTyping() {
  const sel = state.selection;
  if (!sel) return;
  const last = measureCount() - 1;
  if (sel.measure >= last) {
    await fetch("/api/addmeasure", { method: "POST" });
    await loadHits();
  }
  state.selection = { ...sel, measure: sel.measure + 1, at: 0, ref: null, replace: false };
}

// commandNamed finds a command by what somebody typed: its id, or the start
// of what it is called. "tie" finds the tie; "cresc" finds the crescendo.
//
// One match or none. Two commands starting with the same letters is an
// ambiguous thing to have typed, and guessing which was meant is how a line
// of music quietly turns into a key change.
// WORD_COMMANDS are commands with no key: things you run by typing their
// name, in the typing bar or in the console.
//
// They are not in KEY_BINDINGS because everything there answers to a
// keystroke — the table is checked for it, no two of them may share a key,
// and a menu entry for one has to show the key beside it. Keys are scarce
// and these three do not need one; being nameable is the whole of what
// they need.
const WORD_COMMANDS = [
  { id: "transpose", label: "Transpose", run: () => action("transpose") },
  { id: "transpose-up", label: "Transpose up a semitone",
    run: () => transposeBy(1, 1) },
  { id: "transpose-down", label: "Transpose down a semitone",
    run: () => transposeBy(-1, -1) },
  // The typing help offers "tempo" as its example of naming a command by
  // the start of it, and until this was here that example named nothing:
  // the speed is set from a dialog and the dialog had no command.
  { id: "set-tempo", label: "Set tempo", run: () => action("set-tempo") },
  { id: "select-region", label: "Pick up a stretch of bars",
    run: () => action("select-region") },
];

/*
 * Which of them a script may run.
 *
 * run("tie") is most of what a plug-in in any other program does: the
 * editing is already written and named, and a script that could not reach
 * it would have to ask the server for everything again in its own words.
 * So the commands are open to a script — but not all of them, and the
 * line is not where it first looks.
 *
 * What is kept back is not what is dangerous to the music; it is what is
 * not the script's to decide. The file commands are the ones a script has
 * no business having: a script that can save is a script that can write
 * over your work from a score somebody sent you, and that is exactly the
 * door this console does not have. Undo and redo are the person's hands
 * on the last thing that happened, and a script runs as one undo —
 * undoing from inside it undoes the bar before and then goes on writing
 * on top of it. Playing, zooming and the typing bar are the editor rather
 * than the score; a script that left the window somewhere else has done
 * something nobody asked it for.
 *
 * Named by the group they are listed under rather than one by one, so
 * that a command added to the file menu tomorrow is refused by having
 * been added there, and not by somebody remembering to come back here.
 */
const SCRIPT_GROUPS = new Set([
  "Writing", "Note lengths", "Accidentals", "Marks", "Tuplets",
  "Selecting and moving",
]);

// The few inside those groups that are still not a script's: the three
// modes, which a script would leave switched on behind it, and the go-to-bar
// window, which is at(bar) said with a dialog in the way.
const SCRIPT_NOT = new Set(["mouse-writes", "type-music", "piano-mode", "letter-mode",
                            "jump", "jump-mod"]);

// And the ones with no group, which are the commands that answer only to
// their name. Listed rather than allowed wholesale: the others open a
// window and wait, which is not something to do in the middle of a queue.
const SCRIPT_ALSO = new Set(["transpose-up", "transpose-down"]);

function scriptMayRun(cmd) {
  if (!cmd || SCRIPT_NOT.has(cmd.id)) return false;
  return SCRIPT_GROUPS.has(cmd.group || "") || SCRIPT_ALSO.has(cmd.id);
}

// scriptRefusal is what the console says about a command it will not run.
function scriptRefusal(cmd) {
  if (scriptMayRun(cmd)) return "";
  return `${cmd.id} is not a script's to run — a script writes music; ` +
    "the file, undo, playing and the window stay yours";
}

function commandNamed(name) {
  const all = KEY_BINDINGS.concat(WORD_COMMANDS);
  const exact = all.find((c) => c.id === name);
  if (exact) return exact;
  const starts = all.filter((c) =>
    c.id.startsWith(name) || (c.label || "").toLowerCase().startsWith(name));
  if (starts.length === 1) return starts[0];
  const holds = all.filter((c) => (c.label || "").toLowerCase().includes(name));
  return holds.length === 1 ? holds[0] : null;
}

// state.typing is whether the bar is up. It is a mode, like writing with
// the mouse: off until somebody asks for it, and remembered while the score
// is open rather than between sessions, because it is about what you are
// doing this minute.
state.typing = false;

function toggleTypeBar() {
  setTypeBar(!state.typing);
}

function setTypeBar(on) {
  state.typing = !!on && !state.readOnly;
  const tick = $("#type-tick");
  if (tick) tick.textContent = state.typing ? "✓" : "";
  const line = $("#type-line");
  if (line && !state.typing) line.value = "";
  placeTypeBar();
  if (state.typing && line) line.focus();
  status(state.typing
    ? "Type the music: " + typeHint
    : "Typing off");
}

// placeTypeBar shows or hides the line, and says where it is writing.
//
// It is docked under the music rather than standing at the cursor. Standing
// at the cursor put it squarely over the bar being written, which is the one
// thing you have to see while writing it — and it only appeared at all when
// the cursor's bar happened to be among the regions drawn, so closing it and
// opening it again in a bar past the end of the music showed nothing.
//
// What is left of following the cursor is the part that was worth having:
// it says which staff and which bar the next thing typed will go into, so
// the connection is in words instead of in pixels.
function placeTypeBar() {
  const bar = $("#typebar");
  if (!bar) return;
  bar.hidden = !state.typing;
  if (!state.typing) return;

  const hint = $("#type-hint");
  const line = $("#type-line");
  if (hint) {
    hint.textContent = typeHint;
    // Only while there is nothing typed: it is there to be read once, and
    // after that it is in the way of the thing being written.
    hint.hidden = !!(line && line.value);
  }

  const where = $("#type-where");
  if (!where) return;
  const sel = state.selection;
  if (!sel) {
    where.textContent = "Click a bar first";
    return;
  }
  const name = (state.info?.parts || [])[sel.part]?.name || `Staff ${sel.part + 1}`;
  where.textContent = `${name} · bar ${barNumberOf(sel.measure)}`;
}

// setupTypeBar wires the line: Enter writes it, Escape puts it away, and
// everything else is left to the box so that typing a note does not also
// press the key that note is bound to.
function setupTypeBar() {
  const line = $("#type-line");
  if (!line) return;
  line.addEventListener("keydown", async (e) => {
    e.stopPropagation();
    if (e.key === "Escape") {
      e.preventDefault();
      setTypeBar(false);
      $("#canvas-wrap")?.focus?.();
      return;
    }
    if (e.key !== "Enter") return;
    e.preventDefault();
    const what = line.value;
    if (!what.trim()) {
      setTypeBar(false);
      return;
    }
    if (await runTyping(what)) {
      // Cleared on success and left alone on failure, so a line with a
      // mistake in it can be corrected rather than typed again.
      line.value = "";
    }
    placeTypeBar();
    line.focus();
  });
  // The hint is there to be read once; once there is something in the box
  // it is in the way of the thing being written.
  line.addEventListener("input", () => {
    const hint = $("#type-hint");
    if (hint) hint.hidden = !!line.value;
  });
  // Typing in the box is not typing at the score.
  line.addEventListener("keypress", (e) => e.stopPropagation());
  line.addEventListener("keyup", (e) => e.stopPropagation());
}

/* ---------- what the typing line takes ---------- */

// The reference for it, built from the same tables the parser reads.
//
// Built rather than written out, because a reference kept by hand is wrong
// by the second change — and a wrong reference is worse than none, since it
// is believed. The lengths and the marks here are the very objects the
// parser looks things up in, so a length added to the program appears here
// without anybody remembering to add it.

function openTypingHelp() {
  const dlg = $("#typing-help");
  if (!dlg) return;
  drawTypingHelp();
  if (!dlg.open) dlg.showModal();
}

// syntaxRows renders one group of examples.
function syntaxRows(rows) {
  return `<dl class="syntax">` + rows.map(([what, means]) =>
    `<dt>${escapeHTML(what)}</dt><dd>${means}</dd>`).join("") + `</dl>`;
}

function drawTypingHelp() {
  const body = $("#typing-help-body");
  if (!body) return;

  // The lengths, in the order they run, from the table the parser uses.
  const lengths = Object.keys(typeLengths)
    .map(Number).sort((a, b) => a - b)
    .map((n) => [String(n), typeLengths[n]]);

  // The marks, each listed once however many words reach it.
  const seen = new Map();
  for (const word of Object.keys(typeMarks)) {
    const m = typeMarks[word];
    const key = m.kind + (m.name || "");
    if (!seen.has(key)) seen.set(key, { words: [], what: m });
    seen.get(key).words.push(word);
  }
  const marks = [...seen.values()].map(({ words, what }) => [
    words.join(" or "),
    what.kind === "tie" ? "ties each note to the next one"
      : what.kind === "slur" ? "one slur from the first note to the last"
      : escapeHTML(what.name) + " on every note",
  ]);

  body.innerHTML =
    `<h3>a line</h3>` +
    syntaxRows([
      ["8abcdef", "six eighth notes, climbing — this is the whole of it"],
      ["4cde 8fg", "quarters <em>c d e</em>, then eighths <em>f g</em>"],
      ["tie 8abcdef", "the same six, tied together"],
    ]) +
    `<h3>how long</h3>` +
    syntaxRows(lengths.map(([n, name]) => [n, `a ${escapeHTML(name)} note`])
      .concat([["4.", "dotted — as many dots as you write"]])) +
    `<p class="syntax-rule">A length stays until you give another, the way
       holding a note value does. Inside a run of notes it needs a space in
       front of it: the digits straight after a note are its octave.</p>` +
    `<h3>which note</h3>` +
    syntaxRows([
      ["c", "the C nearest the note before it"],
      ["c4", "middle C — the octave is scientific"],
      ["f#3", "F sharp, and <em>s</em> works for the sharp as well"],
      ["a_", "A flat, inside a run"],
      ["bb4", "B flat, where the note stands on its own"],
      ["fn", "F natural, whatever the key signature says"],
      ["[ceg]", "a chord — its notes from the bottom up"],
      ["[c4g4e5]", "a chord wider than an octave, written out"],
      ["+3", "a third above the note before"],
      ["−2", "a step below it"],
      ["r", "a rest, as long as the length in force"],
      ["|", "the next bar, making one where the music has run out"],
    ]) +
    `<p class="syntax-rule">In a run <em>b</em> is the note B — it has to be,
       or <em>8abcdef</em> would start on an A flat. So a flat inside a run
       is written <em>_</em>. A note standing on its own as a whole word
       still takes <em>b</em>, because <em>bb4</em> is how everybody writes
       B flat.</p>` +
    `<p class="syntax-rule">A chord is read from the bottom up, each notehead
       the nearest one above the last: <em>[ca]</em> is a sixth, not an A
       under the C. Its length goes in front of the brackets — a chord is one
       sound and a sound has one length — and inside them a flat is
       <em>_</em>, as it is in a run.</p>` +
    `<h3>marks</h3>` +
    syntaxRows(marks) +
    `<p class="syntax-rule">A mark goes on everything typed after it, and the
       same word again turns it off. They are put on once the line is
       written, because a tie joins a note to the one after it and that note
       does not exist yet.</p>` +
    `<h3>anything else</h3>` +
    syntaxRows([
      ["transpose-up", "a word that is not music runs the command of that name"],
      ["tempo", "the start of a name is enough, where only one command starts that way"],
    ]) +
    `<p class="syntax-rule">A line is read whole before anything is written,
       so a line with a mistake in it writes nothing and says what was wrong
       — with your line still in the box to correct. Everything one line
       writes is taken back by one press of undo.</p>`;
}
