/*
 * AppDelegate.swift
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

import AppKit
import WebKit
import UniformTypeIdentifiers

/// The application.
///
/// It owns the window, the menu bar and the panels; the editor inside it is
/// the same one the web build shows, served from the Go core linked into this
/// binary. The split is deliberate: everything about music stays in Go and is
/// tested headlessly, and everything about being a Mac application stays
/// here, where AppKit already knows the answers.
final class AppDelegate: NSObject, NSApplicationDelegate, WKNavigationDelegate,
                         WKUIDelegate, WKScriptMessageHandler {
    private var window: NSWindow!
    private var web: WKWebView!
    private var ready = false
    /// Where the editor is served from. Kept because the page asks for more
    /// than the page: printing fetches the same document the PDF export
    /// writes, and a path on its own is not something URLSession can fetch.
    private var base: URL!
    /// A file the Finder handed us before the editor had started. Opening it
    /// has to wait, and dropping it would mean double-clicking a score
    /// sometimes opened an empty one.
    private var pending: String?
    /// The MIDI keyboards, read through CoreMIDI because WebKit cannot: see
    /// MIDI.swift.
    private let midi = MIDIIn()

    func applicationDidFinishLaunching(_ note: Notification) {
        guard let url = Engine.start() else {
            fail("Gscore could not start its editor.",
                 "It could not listen on a port of its own, which usually "
                 + "means something is badly wrong with the network stack.")
            return
        }

        base = url

        let config = WKWebViewConfiguration()
        // The editor saves through its own panels and keeps nothing in the
        // page, so a fresh store every launch is one less thing to go stale.
        config.websiteDataStore = .nonPersistent()

        // Tell the page it is inside this application, before it draws
        // anything. It carries a menu bar of its own for the browser and the
        // plain window, and in here that is the second menu bar on the
        // screen — the same commands twice, one of them in the wrong place
        // for a Mac. It hides its own and uses ours.
        //
        // And that printing is ours as well. A web view has no print panel
        // behind it, so the page's own way of printing — opening the pages in
        // another window and asking that to print itself — shows nothing at
        // all in here. Told this, it hands the job over instead. See
        // Printing.
        config.userContentController.addUserScript(WKUserScript(
            source: "window.gscoreNativeMenu = true; window.gscoreNativePrint = true; window.gscoreNativeMidi = true;",
            injectionTime: .atDocumentStart,
            forMainFrameOnly: true))

        // And a way back. The bar is built out of the page's own menus, so
        // when those change — the list of files opened before is the one
        // that does, every time a score is opened — the page has to be able
        // to say so. Without this the bar is whatever it was at launch.
        config.userContentController.add(self, name: "gscore")
        web = WKWebView(frame: .zero, configuration: config)
        web.navigationDelegate = self
        // The microphone has to be asked for by somebody.
        //
        // A web view denies capture unless its UI delegate says otherwise,
        // and it denies it in silence: getUserMedia returns a refusal that
        // looks exactly like a machine with no microphone in it. Recording
        // an instrument into a soundfont is the one thing gscore does that
        // needs one, so the decision is here, where it can be read.
        web.uiDelegate = self
        web.allowsBackForwardNavigationGestures = false
        web.setValue(false, forKey: "drawsBackground")

        // As big as asked for, but never bigger than the screen will show.
        //
        // A window taller than the space between the menu bar and the Dock
        // is centred with its ends off the screen, and what is at its ends
        // is the status line along the bottom — the one place the program
        // answers in words. It was being opened underneath the Dock.
        let wanted = NSSize(width: 1280, height: 820)
        var size = wanted
        if let visible = NSScreen.main?.visibleFrame {
            size.width = min(size.width, visible.width - 40)
            size.height = min(size.height, visible.height - 40)
        }

        window = NSWindow(
            contentRect: NSRect(origin: .zero, size: size),
            styleMask: [.titled, .closable, .miniaturizable, .resizable, .fullSizeContentView],
            backing: .buffered, defer: false)
        window.title = "Gscore"
        window.minSize = NSSize(width: 720, height: 480)
        window.contentView = web
        window.setFrameAutosaveName("gscore.main")
        window.center()
        // And wherever it ended up, bring it back onto the screen: a frame
        // remembered from a larger display, or from before the Dock moved,
        // is restored as it was and hangs off the edge.
        if let visible = NSScreen.main?.visibleFrame,
           !visible.contains(window.frame) {
            var f = window.frame
            f.size.width = min(f.width, visible.width)
            f.size.height = min(f.height, visible.height)
            f.origin.x = max(visible.minX, min(f.origin.x, visible.maxX - f.width))
            f.origin.y = max(visible.minY, min(f.origin.y, visible.maxY - f.height))
            window.setFrame(f, display: false)
        }
        window.makeKeyAndOrderFront(nil)

        Menus.install(target: self)
        // The music font, for the pictures beside the menu entries. It
        // arrives after the bar has been put up, so the bar is made again
        // once it is here.
        // Asked for whether or not the page has finished loading. The font
        // is a local fetch of under a megabyte and nearly always arrives
        // first, so waiting for the page here meant this did nothing at
        // all and the pictures depended on some later rebuild happening to
        // come after the font. Rebuilding early costs nothing: the bar is
        // only replaced when the page answers with its menus, and left as
        // it is when it cannot.
        Glyphs.load(from: url) { [weak self] in
            self?.rebuildMenus()
        }
        NSApp.setActivationPolicy(.regular)
        NSApp.activate(ignoringOtherApps: true)

        // A key pressed on the keyboard listened to, handed to the score in
        // front; and the list of keyboards, sent again when it changes.
        midi.onNote = { [weak self] note, velocity in
            self?.call("window.gscoreMidiIn && window.gscoreMidiIn(\(note), \(velocity))")
        }
        midi.onChange = { [weak self] in self?.sendMidiSources() }

        web.load(URLRequest(url: url))
    }

    /// The keyboards there are, to the page.
    private func sendMidiSources() {
        guard let json = try? JSONSerialization.data(withJSONObject: midi.sources()),
              let text = String(data: json, encoding: .utf8) else { return }
        call("window.gscoreMidiSources && window.gscoreMidiSources(\(text))")
    }

    /// Runs a line of script in the page, once there is a page to run it in.
    private func call(_ script: String) {
        guard ready else { return }
        web.evaluateJavaScript(script)
    }

    func applicationShouldTerminateAfterLastWindowClosed(_ app: NSApplication) -> Bool {
        true
    }

    // MARK: - Documents

    /// The Finder opening a score on us: a double-click, a drop on the icon,
    /// or the file given on the command line.
    func application(_ app: NSApplication, open urls: [URL]) {
        guard let url = urls.first else { return }
        open(path: url.path)
    }

    func application(_ sender: NSApplication, openFile filename: String) -> Bool {
        open(path: filename)
        return true
    }

    @objc func openDocument(_ sender: Any?) {
        let panel = NSOpenPanel()
        panel.title = "Open score"
        panel.allowsMultipleSelection = false
        panel.canChooseDirectories = false
        panel.allowedContentTypes = Self.readableTypes
        panel.beginSheetModal(for: window) { answer in
            guard answer == .OK, let url = panel.url else { return }
            self.open(path: url.path)
        }
    }

    /// Everything the importers read. The list is here rather than guessed at
    /// from the plist, so the panel offers exactly what will open.
    private static var readableTypes: [UTType] {
        ["gscore", "abc", "mscz", "mscx", "musicxml", "mxl", "xml",
         "nwc", "nwctxt", "musx", "gmn", "tab", "btab", "txt", "gp3", "gp4", "gp5", "ptb", "pmw",
         "maestro", "mid", "midi", "kar", "mei", "krn"].compactMap { UTType(filenameExtension: $0) }
    }

    private func open(path: String) {
        guard ready else {
            pending = path
            return
        }
        NSDocumentController.shared.noteNewRecentDocumentURL(URL(fileURLWithPath: path))
        // Handed to the editor by its path, which opens it in a tab of its
        // own — or in the one in front, where that is the empty score gscore
        // opened on — or brings forward the tab it is already open in. The
        // editor says what went wrong where it went wrong, and names the
        // window after the score in front. See tabs.js.
        run("open-path:" + path)
    }

    // MARK: - Commands

    /// Every menu item that is not a system one comes through here and is
    /// sent to the editor by name.
    @objc func runCommand(_ sender: NSMenuItem) {
        guard let name = sender.representedObject as? String else { return }
        // Cut, Copy and Paste belong to whatever has the focus. In a box
        // of words — the chat prompt, a title, a search — that is the
        // words, and the web view does the editing itself, as it would
        // in a browser; on the score it is the music, which the editor
        // does. Sent to the editor either way, the words could not be
        // pasted into at all: ⌘V in the chat prompt pasted bars.
        if let sel = AppDelegate.editingSelectors[name] {
            // The page is the tabs, and each score is a frame inside it, so
            // what has the focus is looked for inside the frame that has it.
            web.evaluateJavaScript(
                "(() => { let d = document; try { while (d.activeElement && d.activeElement.tagName === 'IFRAME') d = d.activeElement.contentDocument; } catch (_) {} return !!(d && d.activeElement && d.activeElement.matches('input, textarea')); })()"
            ) { result, _ in
                if (result as? Bool) == true {
                    NSApp.sendAction(sel, to: nil, from: nil)
                } else {
                    self.run(name)
                }
            }
            return
        }
        run(name)
    }

    /// The system's own editing actions, by the editor command that
    /// stands in for each on the score.
    private static let editingSelectors: [String: Selector] = [
        "cut": #selector(NSText.cut(_:)),
        "copy": #selector(NSText.copy(_:)),
        "paste": #selector(NSText.paste(_:)),
    ]

    private func run(_ command: String) {
        guard ready else { return }
        let quoted = command.replacingOccurrences(of: "\\", with: "\\\\")
                            .replacingOccurrences(of: "'", with: "\\'")
        web.evaluateJavaScript("window.gscoreCommand && window.gscoreCommand('\(quoted)')")
    }

    func userContentController(_ controller: WKUserContentController,
                               didReceive message: WKScriptMessage) {
        guard let what = message.body as? String else { return }
        switch what {
        case "menus":
            // Once: the page is up and talking, so there is nothing to wait
            // for and nothing to retry.
            rebuildMenus(tries: 1)
        case "midi-sources":
            // The page asking which keyboards there are.
            sendMidiSources()
        case let what where what.hasPrefix("midi-listen:"):
            // Which one to listen to; nothing after the colon is none.
            let id = String(what.dropFirst("midi-listen:".count))
            midi.listen(to: id.isEmpty ? nil : id)
        case "close-window":
            // Command-W with one tab left. A tab is the page's to close and
            // it closes its own; the last of them is the window, which is
            // ours, so the page asks. Through performClose, so that the
            // window is asked first whether it may — the same question the
            // red button puts.
            window.performClose(nil)
        case let title where title.hasPrefix("title:"):
            // What the score is called, with a star on it while there is
            // work that is not on the disk. The page is the only thing that
            // knows either: a title set when the Finder handed us a file
            // never hears about the editing that follows, and never hears
            // about a file opened from inside the editor at all.
            window.title = String(title.dropFirst("title:".count)) + " — Gscore"
        case let what where what.hasPrefix("print:"):
            // What to print was decided in the editor's own dialog — the
            // tune, the book or the parts, counted rests, concert pitch —
            // and arrives as the address that answers with those pages.
            Printing.show(path: String(what.dropFirst("print:".count)),
                          base: base, over: window)
        default:
            break
        }
    }

    /// Whether the page may use the microphone or the camera.
    ///
    /// The page is gscore's own, served from this process on the loopback
    /// address — there is nobody else it could be. So the microphone is
    /// granted and the camera is not: nothing here has any use for one,
    /// and a program that asks for a camera it never uses is a program
    /// people stop trusting.
    ///
    /// macOS still asks the person the first time, through the system's
    /// own panel, and will not ask at all unless the bundle carries an
    /// NSMicrophoneUsageDescription saying what it is for. See Info.plist.
    func webView(_ view: WKWebView,
                 requestMediaCapturePermissionFor origin: WKSecurityOrigin,
                 initiatedByFrame frame: WKFrameInfo,
                 type: WKMediaCaptureType,
                 decisionHandler: @escaping (WKPermissionDecision) -> Void) {
        decisionHandler(type == .microphone ? .grant : .deny)
    }

    func webView(_ view: WKWebView, didFinish navigation: WKNavigation!) {
        ready = true
        rebuildMenus()
        if let path = pending {
            pending = nil
            open(path: path)
        }
    }

    /// Ask the editor what it can do, and make the menu bar out of the
    /// answer.
    ///
    /// The bar installed at launch is a skeleton — enough to exist before
    /// the page has loaded. The real list of commands lives in the page's
    /// own menus and grows with every feature; read once, here, it cannot
    /// fall behind the way a second list written by hand does.
    private func rebuildMenus(tries: Int = 25) {
        // The page finishing loading is not the editor being ready: it sets
        // itself up asynchronously — fetching the score, the layout and the
        // symbols — and names its commands at the end of that. So this asks
        // again until there is an answer rather than once into the gap.
        let js = "window.gscoreMenuTree ? JSON.stringify(window.gscoreMenuTree()) : ''"
        web.evaluateJavaScript(js) { [weak self] result, _ in
            guard let self else { return }
            if let text = result as? String, !text.isEmpty,
               let data = text.data(using: .utf8),
               let tree = try? JSONSerialization.jsonObject(with: data)
                   as? [[String: Any]], !tree.isEmpty {
                Menus.rebuild(from: tree, target: self)
                return
            }
            guard tries > 1 else { return } // leave the bar it was given
            DispatchQueue.main.asyncAfter(deadline: .now() + 0.2) {
                self.rebuildMenus(tries: tries - 1)
            }
        }
    }

    private func fail(_ message: String, _ detail: String) {
        let alert = NSAlert()
        alert.alertStyle = .critical
        alert.messageText = message
        alert.informativeText = detail
        alert.runModal()
    }
}
