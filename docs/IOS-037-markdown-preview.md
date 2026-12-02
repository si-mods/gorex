---
name: IOS-037
description: "Rex Go opens a tapped Markdown file as a rendered document in an app-built web page with no script, with a Rendered/Source switch, instead of Quick Look. Use when you change Markdown viewing, MarkdownHTML, MarkdownPreviewController, or the url.open file decision."
metadata:
  created: "2026-11-29"
  updated: "2026-12-02"
---

# IOS-037: Rex Go iOS: Markdown files as documents

Status: built.

This doc adds an in-app viewer for Markdown files. It extends [IOS-028](IOS-028-html-viewer.md), whose HTML viewer keeps its own path, and [IOS-036](IOS-036-url-open.md), whose `file:` decision now sends a Markdown path to this viewer and reports `markdown`.

## Problem

A tap on a file path in a terminal downloads the file and shows it in Quick Look ([WEB-001](WEB-001-open-files.md)). Quick Look shows an HTML page richly, and `HTMLViewerController` shows HTML with its relative assets. A `.md` file has no such path: Quick Look shows its text with the markup, which is hard to read. Agents write reports, plans and notes as Markdown and print their paths, so a person sees source where a document was meant.

## Goal

- A tapped `.md` or `.markdown` path opens as a readable document: headings, lists, tables, blockquotes, code blocks and links.
- A Rendered/Source switch shows the same file as a monospaced source text, and Done closes the viewer.
- Every other file keeps the Quick Look preview it has today.
- The page runs no script and loads nothing from the network.

## Non-goals

- Editing or saving the file. The viewer is read-only, as Quick Look's is.
- Collecting a history of Markdown files, or a table of contents.
- Fetching remote web images (`http://` or `https://`): only relative local images under the Markdown file's directory stream from the host.
- A server change. `client.reply` keeps its `opened` word vocabulary and gains `markdown`.

## Design

### Behavior

- `TerminalView.openFile` downloads the tapped file exactly as before, with the same spinner and the same cancel. `TerminalView.preview` checks `MarkdownHTML.isMarkdown` on the saved file's name.
- A Markdown file opens `MarkdownPreviewController` in a full-screen `UINavigationController`, in the terminal's light or dark appearance, as an HTML file opens [IOS-028](IOS-028-html-viewer.md)'s viewer.
- The navigation bar shows the file's name. Its trailing items are the Rendered/Source segmented control, Share (`square.and.arrow.up`), and Done.
- All three trailing items hide the bar's shared background (`hidesSharedBackground`): iOS 26 otherwise draws a glass capsule behind each item, which next to the switch's own capsule read as a doubled background. Done is a plain checkmark glyph, not the filled `systemItem: .done` treatment, Share is a bare glyph that opens the system share sheet for the downloaded `.md` file (anchored to the share button for popover presentation on wide screens such as iPhone Duo and iPad), and the switch keeps its capsule and its selected segment.
- Rendered shows the document in a web view served from `gorex-file://local/<entryName>` through `HTMLSchemeHandler` ([IOS-028](IOS-028-html-viewer.md)), so relative local images (`./diagram.png`, `assets/shot.jpg`) stream on demand from the host confined to the Markdown file's directory. Source shows the file's text in a monospaced, read-only text view.
- A link to `http` or `https` opens in Safari. A fragment link inside the document scrolls it. A `file:` or `gorex-file:` link that names this same file shows the document again, and a relative `gorex-file:` link under the file's directory downloads and previews that sibling file. Every other scheme and path does nothing.
- Done, or a dismissal from outside, removes the file's temporary folder, as Quick Look's preview does, and restores the keyboard if it was up.
- A `url.open` call with a `file:` link whose path is Markdown downloads the file as [IOS-036](IOS-036-url-open.md) describes, shows the viewer, and answers `opened: "markdown"`. Other files answer `opened: "quicklook"`. A viewer that is already up is dismissed before the next file shows, so files do not stack.

### Model

- `MarkdownHTML.body(_:)` renders a document's blocks. Markdown's rules are these: a fenced code block (with an optional language), an indented code block, headings of one to six `#`, bullet and ordered lists with the items nested under them, blockquotes, `---` as a rule, and tables of a header, a dash rule and rows.
- Inline text carries `` `code` ``, `**bold**`, `*italic*` and `_italic_`, `[text](url)` and `![alt](src)`.
- `MarkdownHTML.page(_:)` wraps the blocks in one page with a style for the phone's light or dark appearance. The style gives GitHub-like type, monospaced code, bordered tables and quoted blocks.
- `MarkdownLink.destination(of:hostPath:localFile:)` is the whole link rule, a pure function of the link, the file's path on the host and the downloaded copy. A test needs no UIKit.

### Code

- `ios/GoRex/Terminal/MarkdownHTML.swift`: `MarkdownHTML` (the converter, `isMarkdown`, `page`, `body`, `escape`) and `MarkdownLink` (the link decision).
- `ios/GoRex/Terminal/MarkdownPreview.swift`: `MarkdownPreviewController`, the web view, the source view, the switch and the dismissal.
- `ios/GoRex/Terminal/TerminalView+Open.swift`: the Markdown branch of `preview`, and `presentFullScreen`, which gives both file viewers the terminal's appearance.
- `ios/GoRex/Rex/URLOpen.swift`: `Target.markdown`, the `.md` branch of the `file:` decision, the viewer in `URLOpenRunner.file`, and the replacement rule of `showPreview`.
- `ios/GoRex/Localizable.xcstrings`: the words Rendered and View.
- `ios/project.yml`: the two new files in the test target.

## Alternatives

- **Quick Look with a rendered preview extension.** Would keep the download and close path, but needs an app extension target, a second process and a saved file the extension may not read. The web view is the app's own.
- **A web view over the raw file with a bundled Markdown library.** Adds a third-party dependency and script in a page built from an untrusted file. The converter is one Swift file with no dependency.
- **Showing source only.** No work at all, and it is today's behavior, which the problem names as insufficient.

## Security

- Every text path escapes its characters: headings, paragraphs, code, lists, tables, quotes, link text and image alt text. A file cannot add markup, an element or an attribute of its own.
- The web view has JavaScript disabled in its configuration and its page carries no script. Nothing in the viewer evaluates a string.
- The page names no remote network resource. The converter drops an image whose source is a web address and shows only its alt text, while relative local images load strictly through `HTMLSchemeHandler` under the Markdown file's directory (rejecting `..` traversal).
- The web view uses a non-persistent data store, so cookies and caches do not survive it.
- A link leaves the page only in bounded ways: `http` and `https` open in Safari, a link to this same file shows the document again, a link inside the document scrolls it, and a relative sibling file under the same directory opens through `openFile`. Every other scheme and path outside the directory is ignored, so a file cannot make another app open or climb out of its folder.
- The downloaded file lands in the app's temporary folder, which goes as the viewer closes.

## Tests

- `ios/GoRexTests/MarkdownTests.swift` runs the converter and the link rule: escaping of `<script>`, `&`, quotes in code and in a link's URL; headings; a fenced block with a language; an indented block; a nested list; an ordered list; a table; a blockquote; a rule; bold, italic and a link; an image of a web address dropped and a local image kept; an empty document; CRLF and lone CR input; the `.md` name rule; and the link destinations that stay in Safari, show the same file, or go nowhere.
- `ios/GoRexTests/URLOpenTests.swift` adds the Markdown decision and the `markdown` reply word, and keeps the Quick Look case for other files.
- Simulator check: open each of a README with a table and code, a file with a link, and a `.md` file from a `url.open` call. Switch Rendered and Source, tap a web link and a same-file link, then close and check that the downloaded folder is gone.
- Simulator check of the bar, in dark and light: Done is one checkmark glyph and the switch one capsule with a visible selection, in both Rendered and Source, with no second background around either (`docs/screenshots/markdown-navbar/`).

## Phases

1. The converter, the viewer, the two integrations and the tests (built).
