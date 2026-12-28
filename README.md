# YamCheck

Offline macOS app to edit, sort and compare YAML secrets, for example two versions of a
Google Secret Manager secret. Written in Go. Texts exist only in memory.

## Download

Get the disk image from [Releases](https://github.com/saucon/YamCheck/releases). It needs a Mac
with Apple silicon and macOS 12 or later. Open it and drag YamCheck to Applications.

The app is not notarized by Apple, so macOS blocks the first start. Allow it in System
Settings, Privacy & Security, **Open Anyway**. Compare the SHA-256 checksum in the release
notes first (`shasum -a 256 <file>`), or build the app yourself.

**Updates:** the bottom bar shows the version. **Check for updates** opens the releases page in
your browser, because the app itself has no network access. It never updates on its own.

## Build and run

Needs Go 1.26 and the Xcode command line tools.

```bash
make run      # build, sign and open dist/YamCheck.app
make dmg      # build dist/YamCheck.dmg for installing
make verify   # show signature and entitlements of the built app
make test     # tests with race detector
make check    # format, vet, staticcheck, gosec
make generate # regenerate dependency wiring
```

To install, open the disk image and drag the app to Applications. The app is signed ad hoc and
not notarized, so macOS blocks it on other Macs until it is allowed in System Settings,
Privacy & Security. It is built for the processor type of the Mac that builds it. Always start the app bundle: the
bare binary has no sandbox, and the footer says so in red.

## Use

1. Copy the current secret in the GCP console and click **Paste** under *Old*.
2. Paste it under *New* as well (copy it again, pasting clears the clipboard), then edit.
3. Compare, then click **Copy** under *New* and paste it into the console within 30
   seconds. A copy works for one paste.

| View | Shortcut | Shows |
|---|---|---|
| Edit | Cmd+1 | All files as editable columns, differing lines marked while you type |
| Side by side | Cmd+2 | Aligned rows with the changed characters highlighted |
| Git diff | Cmd+3 | Unified hunks of each file against the base |
| Keys | Cmd+4 | Values per key path, ignoring order, formatting and comments |
| Base64 | Cmd+5 | Text on the left, its Base64 on the right |
| Merge check | Cmd+6 | Whether all files load together as one configuration |

- The left side lists all files with their added and removed lines, like a pull request on
  GitHub. Click one to go to it. **Add file** puts another file with its own Old and New
  below the others. Names can be edited. **Fold** collapses a file.
- With many files, use **Fold all** and click the one to work on: in *Edit* it gets all the
  free space. Untick **File list** to use the full width.
- *Keys* labels every key that is new or removed and shows the totals.
- **All files in one list** in *Keys* shows the keys of all files as a single alphabetical list,
  with the file each key belongs to. A key defined in two files appears twice.
- **Previous change** and **Next change** go through the changes of all files.
- **Add version** adds a column to one file. All its versions are compared with the *base*.
- **Sort A-Z** orders object keys at every depth, ignoring case. List order is kept. The
  result is parsed again and rejected if any value or comment differs. Blank lines and
  spacing can change. Cmd+Z reverts it.
- Changed words are highlighted within changed lines, in every view. In long tokens such
  as certificates only the differing characters are marked.
- **A-** and **A+** (Cmd+- and Cmd+=, Cmd+0 to reset) change the size of the YAML text.
- **Hide comments** appears when a file has comments. It leaves them out of *Side by side*
  and *Git diff*, and out of the change counts. In *Edit* they only fade, because text that
  can be edited should not be invisible. Copying always includes comments.
- Duplicate keys, syntax errors and texts above the 64 KiB Secret Manager limit are reported.

- Drag the bar below a file in *Edit* to change its height.
- YAML is colored by role: keys, texts, numbers, constants, comments and references. While
  values are hidden, the color does not tell their type.

### Merge check

Some services load several secrets and merge them strictly into one configuration: every key
may exist only once. This view predicts the result for a loader that parses with
[viper](https://github.com/spf13/viper). Add one file per secret, in loading order. The last
version of each file takes part. While it is empty, the base is used instead.

- **Stops the service from starting:** keys defined in several files, a value in one file and
  an object in another, keys written twice, unreadable files. A loader stops at the
  first problem, this view lists all of them.
- **Loads, but check this:** data that disappears without an error, such as empty values, the
  keys `Port` and `port` in one file, or anything after a second `---`.
- **Missing, changed, moved, added:** the merged new texts against the merged old ones. A key
  that moved to another secret is not reported as missing. It has its own section, depending
  on whether its value changed as well.
- **Merged result:** every key with its value, file and line, if the merge works.

Click a place to open that line in *Edit*.

The rules were compared with viper 1.21.0 on random texts. The prediction can be
wrong if one file has both a key with a dot in its name, such as `a.b:`, and the same path
written as nested objects. What viper does then is partly random, so avoid it.

### Base64

Paste or type any text up to 256 KiB, such as a PEM file, and copy the result: standard
Base64 with padding, on one line. The exact bytes are encoded. The line above the text says
whether it ends with a line break, since that changes the result. Vim keys do not apply here.

### Sharing your screen

**Hide values** is on at every start. Values, comments and block text are replaced by dots in
every view, while keys and red or green lines stay visible. *Edit* hides keys too. Copy still
gives the real text. Cmd+L shows the values and hides them again: do that before you share.

The window is also excluded from screen capture, but do not rely on that for meetings: macOS
lets newer capture tools ignore it. Sharing a single tab or window instead of the whole
screen is safe as well.

### Vim keys

Optional, switched on with **Vim keys** in the *Edit* view. The mode is shown above the text.

| | Keys |
|---|---|
| Move | `h j k l`, `w b e W B E`, `0 ^ $`, `gg G`, `{ }`, `f F t T ; ,`, Ctrl+D, Ctrl+U, arrows |
| Delete, change, copy | `d c y` with a movement, `iw aw i" a" i' a'`, or doubled for lines; `x X D C s S Y r` |
| Select | `v`, `V`, `o`, then `d c y p > <` |
| Paste | `p P` |
| Insert | `i a I A o O`, Escape to leave |
| Other | `u`, Ctrl+R, `>> <<`, counts such as `3dd` |

`y`, `d` and `p` use a register inside the app that all files share. It never touches the
system clipboard: use Cmd+C to copy for other apps. Search, macros, `.` and `:` commands are
not included.

## Protection

| Threat | Measure |
|---|---|
| Network access | App Sandbox without network entitlement, enforced by macOS |
| Files, crash dumps | No save function, no file entitlement, core dumps off, window state not saved |
| Reading process memory | Hardened runtime, debugger attach denied |
| Typing or clicking by software | Key and mouse button events that carry another process id are dropped and counted in the footer |
| Key loggers | Secure keyboard entry while the window has focus |
| Accessibility API | The interface is drawn as pixels and exposes no text |
| Input methods | Only Latin keyboards are allowed, like in password fields |
| Screenshots | Window excluded from capture; content hidden while another app has focus |
| Clipboard | Cleared after pasting here. Copies work for one paste: the text is handed over when a program reads it, then the clipboard is cleared. Unread copies expire after 30 seconds. Copies stay off other devices and are marked as concealed for clipboard managers |

Limits you should know:

- If a paste comes out empty, another program read the copy first. That can be a clipboard
  manager or something hostile. The footer reports every read, so treat the secret as leaked.
- While a secret is on the clipboard, any program running as you can read it. That includes
  the moment between copying in the browser and pasting here.
- Recent macOS versions let some capture tools, including meeting apps, ignore the window
  exclusion. Use *Hide values* while sharing and keep *Hide when unfocused* on.
- Malware running as root, or a modified copy of the app, defeats all of this. The local
  signature is ad hoc: it proves integrity, not origin.
- Another program running as you can quit or kill the app, and unsaved texts are lost.
- The input filter does not see text that an input method or dictation inserts, nor requests
  to quit or close. The process id is set by macOS for normal senders, but do not take the
  filter as proof against a program written to defeat it.
- An input method that you installed and use can read the text you edit.
- While values are hidden, *Edit* shows one dot per character, so line lengths are visible.
- If a paste is refused, for example because the text is too large, the clipboard is not
  cleared, so that nothing is lost.
- Do not run the app from a folder that other programs or coding agents can change. Install it
  from the released disk image.
- Tools that remap keys by sending new events can be blocked by the input filter.
- Fonts are embedded and cover Latin, Greek and Cyrillic. Other characters show as boxes
  but are kept and compared correctly.
