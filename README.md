<div align="center">

<img src="docs/icon.png" width="128" alt="YamCheck icon">

# YamCheck

**Compare, edit and sort YAML secrets on your Mac, fully offline.**

[![Release](https://img.shields.io/github/v/release/saucon/YamCheck)](https://github.com/saucon/YamCheck/releases)
![macOS 12 or later](https://img.shields.io/badge/macOS-12%2B-black?logo=apple)
![Go 1.26](https://img.shields.io/badge/Go-1.26-00ADD8?logo=go&logoColor=white)

[Install](#install) · [Quick start](#quick-start) · [Views](#views) · [Security](#security) · [Build](#build-from-source)

</div>

---

YamCheck shows what changed between two versions of a YAML secret, such as one from Google
Secret Manager, before you publish it.

```diff
 database:
   host: db.internal
-  password: old-example
+  password: new-example
+  pool_size: 20
```

- **Offline.** macOS blocks all network access for the app.
- **Nothing on disk.** Texts exist only in memory. There is no save function.
- **Safe to show.** Values are hidden at every start until you reveal them.
- **More than a diff.** Compare by key, sort A-Z, encode Base64, and check whether several
  secrets merge into one configuration.

## Install

You need a Mac with **Apple silicon** and **macOS 12 or later**.

1. Download the disk image from [Releases](https://github.com/saucon/YamCheck/releases).
2. Compare its checksum with the one in the release notes: `shasum -a 256 <file>`
3. Open it and drag **YamCheck** to **Applications**.
4. Start the app. macOS blocks the first start, because the app is not notarized by Apple.
5. Allow it in **System Settings → Privacy & Security → Open Anyway**.

Prefer not to trust a download? [Build it yourself](#build-from-source).

**Updates:** the app never updates on its own. The bottom bar shows your version, and
**Check for updates** opens the releases page in your browser.

## Quick start

1. **Copy** the current secret in the Google Cloud console.
2. Click **Paste** under *Old*.
3. Copy the secret again, because pasting clears the clipboard. Click **Paste** under *New*.
4. **Edit** the new version, then check the changes in the other views.
5. Click **Copy** under *New* and paste it into the console **within 30 seconds**.

> [!NOTE]
> Each copy works for **one paste**. After that, or after 30 seconds, the clipboard is cleared.

## Views

| View | Shortcut | What it shows |
|---|:---:|---|
| **Edit** | <kbd>Cmd</kbd> <kbd>1</kbd> | All files as editable columns, with differing lines marked while you type |
| **Side by side** | <kbd>Cmd</kbd> <kbd>2</kbd> | Aligned rows with the changed characters highlighted |
| **Git diff** | <kbd>Cmd</kbd> <kbd>3</kbd> | Unified hunks of each file against the base |
| **Keys** | <kbd>Cmd</kbd> <kbd>4</kbd> | Values per key path, ignoring order, formatting and comments |
| **Merge check** | <kbd>Cmd</kbd> <kbd>5</kbd> | Whether all files load together as one configuration |

Other shortcuts:

| Shortcut | Action |
|:---:|---|
| <kbd>Cmd</kbd> <kbd>L</kbd> | Show or hide values |
| <kbd>Cmd</kbd> <kbd>F</kbd> | Search in the current view |
| <kbd>Enter</kbd> / <kbd>Shift</kbd> <kbd>Enter</kbd> | Next or previous match (also <kbd>Cmd</kbd> <kbd>G</kbd> / <kbd>Cmd</kbd> <kbd>Shift</kbd> <kbd>G</kbd>) |
| <kbd>Esc</kbd> | Close the search |
| <kbd>Cmd</kbd> <kbd>6</kbd> | Open the Base64 tool |
| <kbd>Cmd</kbd> <kbd>=</kbd> / <kbd>Cmd</kbd> <kbd>-</kbd> | Make the YAML text larger or smaller (also **A+** and **A-**) |
| <kbd>Cmd</kbd> <kbd>0</kbd> | Reset the text size |
| <kbd>Cmd</kbd> <kbd>Z</kbd> | Undo in the editor, including a sort |

## Features

### Work with several files

- **Add file** puts another file, with its own *Old* and *New*, below the others. You can
  rename it.
- **Add version** adds a column to one file. All versions are compared with the *base*.
- **File list** on the left shows the added and removed lines per file. Click a file to go to
  it, or untick the list to use the full width.
- **Fold** collapses one file, **Fold all** collapses every file. Then click the one to work
  on: in *Edit* it gets all the free space.
- Drag the bar below a file in *Edit* to change its height.

### Find what changed

- **Previous change** and **Next change** step through the changes of all files.
- Changed words are highlighted in every view. In long tokens such as certificates, only the
  differing characters are marked.
- *Keys* labels new and removed keys and shows the totals. **All files in one list** sorts the
  keys of all files alphabetically and names the file of each. A key defined in two files
  appears twice.
- **Hide comments** leaves comments out of *Side by side*, *Git diff* and the change counts. In
  *Edit* they only fade. Copying always includes them.

### Search

**Find** or <kbd>Cmd</kbd> <kbd>F</kbd> searches everything the current view lists, in all files.
All matches are highlighted, and folded files open when a match is in them. **Match case**,
**Whole word** and **Regex** narrow the search. Text selected in an editor becomes the query.

Hidden values are never searched, so show them first with <kbd>Cmd</kbd> <kbd>L</kbd>. Hiding them
again also clears the query. While values are hidden, only keys can be found, and nothing in *Edit*.

### Merge old files into one

If several files have an *Old* text, **Merge old files into one new** in *Edit* writes all of them
into *New* of the first one. Objects with the same path are combined, and a key with the same value
everywhere is kept once. If files define a key differently, nothing is merged and the keys are
named. Values and comments are checked afterwards, but blank lines and spacing can change.
<kbd>Cmd</kbd> <kbd>Z</kbd> in that text reverts it.

### Clean up

- **Sort A-Z** orders object keys at every depth, ignoring case. List order is kept. The result
  is rejected if any value or comment differs, but blank lines and spacing can change.
- Duplicate keys, syntax errors and texts above the 64 KiB Secret Manager limit are reported.
- YAML is colored by role: keys, texts, numbers, constants, comments and references. While
  values are hidden, the color does not reveal their type.

### Merge check

Some services load several secrets and merge them strictly into one configuration, where every
key may exist only once. This view predicts the result for a loader that parses with
[viper](https://github.com/spf13/viper).

Add one file per secret, **in loading order**. The last version of each file is used, or the
base while that version is empty. Files merged with **Merge old files into one new** count only
once, in the merged text.

| Section | Meaning |
|---|---|
| **Stops the service from starting** | Keys defined in several files, a value in one file and an object in another, keys written twice, unreadable files. A loader stops at the first problem, this view lists all of them. |
| **Loads, but check this** | Data that disappears without an error: empty values, `Port` and `port` in one file, or anything after a second `---`. |
| **Missing, changed, moved, added** | The merged new texts against the merged old ones. A key that moved to another secret is listed as moved, not missing, and separately if its value changed too. |
| **Merged result** | Every key with its value, file and line, if the merge works. |

Click a place to open that line in *Edit*.

> [!WARNING]
> The rules were compared with viper 1.21.0 on random texts, but the prediction can be wrong if
> one file has both a key with a dot in its name, such as `a.b:`, and the same path as nested
> objects. What viper does then is partly random, so avoid it.

### Base64 tool

A separate tool that has nothing to do with your files. Open it with **Base64 tool** in the bottom
bar, and click that again to go back.

Paste or type any text up to 256 KiB, such as a PEM file, and copy the result: standard Base64
with padding, on one line. The exact bytes are encoded. The line above the text says whether it
ends with a line break, since that changes the result.

### Vim keys

Optional. Switch on **Vim keys** in the *Edit* view. The mode is shown above the text.

<details>
<summary><b>Show supported keys</b></summary>

<br>

| | Keys |
|---|---|
| Move | `h j k l`, `w b e W B E`, `0 ^ $`, `gg G`, `{ }`, `f F t T ; ,`, Ctrl+D, Ctrl+U, arrows |
| Delete, change, copy | `d c y` with a movement, `iw aw i" a" i' a'`, or doubled for lines; `x X D C s S Y r` |
| Select | `v`, `V`, `o`, then `d c y p > <` |
| Paste | `p P` |
| Insert | `i a I A o O`, Escape to leave |
| Other | `u`, Ctrl+R, `>> <<`, counts such as `3dd` |

`y`, `d` and `p` use a register inside the app that all files share. It never touches the
system clipboard: use Cmd+C to copy for other apps.

Search, macros, `.` and `:` commands are not included. Vim keys do not apply in the
*Base64 tool*.

</details>

## Security

### Sharing your screen

**Hide values** is on at every start. Press <kbd>Cmd</kbd> <kbd>L</kbd> to show the values, and
again to hide them **before you share**.

- Values, comments and block text become dots in every view. Keys and red or green lines stay
  visible, except in *Edit*, which hides keys too.
- **Copy** still gives the real text.
- The window is also excluded from screen capture, but do not rely on that in meetings: macOS
  lets newer capture tools ignore it.
- Sharing a single other tab or window instead of the whole screen is safe as well.

### How secrets are protected

| Threat | Measure |
|---|---|
| **Network access** | App Sandbox without network entitlement, enforced by macOS |
| **Files, crash dumps** | No save function, no file entitlement, core dumps off, window state not saved |
| **Reading process memory** | Hardened runtime, debugger attach denied |
| **Typing or clicking by software** | Key and mouse button events that carry another process id are dropped and counted in the footer |
| **Key loggers** | Secure keyboard entry while the window has focus |
| **Accessibility API** | The interface is drawn as pixels and exposes no text |
| **Input methods** | Only Latin keyboards are allowed, like in password fields |
| **Screenshots** | Window excluded from capture; content hidden while another app has focus |
| **Clipboard** | Cleared after pasting here. Copies work for one paste and expire after 30 seconds. They stay off other devices and are marked as concealed for clipboard managers |

### Know the limits

> [!IMPORTANT]
> **If a paste comes out empty, treat the secret as leaked.** Another program read the copy
> first, perhaps a clipboard manager, perhaps something hostile. The footer reports every read.

**Clipboard**

- While a secret is on the clipboard, any program running as you can read it. That includes the
  moment between copying in the browser and pasting here.
- If a paste is refused, for example because the text is too large, the clipboard is not
  cleared, so that nothing is lost.

**Screen**

- Some capture tools, including meeting apps, can ignore the window exclusion on recent macOS
  versions. Use *Hide values* while sharing and keep *Hide when unfocused* on.
- While values are hidden, *Edit* shows one dot per character, so line lengths are visible.

**Other programs**

- Malware running as root, or a modified copy of the app, defeats all of this. The local
  signature is ad hoc: it proves integrity, not origin.
- Do not run the app from a folder that other programs or coding agents can change. Install it
  from the released disk image.
- Another program running as you can quit or kill the app, and unsaved texts are lost.

**Keyboard and input**

- The input filter does not see text that an input method or dictation inserts, nor requests to
  quit or close. macOS sets the process id for normal senders, but do not take the filter as
  proof against a program written to defeat it.
- An input method that you installed and use can read the text you edit.
- Tools that remap keys by sending new events can be blocked by the input filter.

**Fonts**

- Embedded fonts cover Latin, Greek and Cyrillic. Other characters show as boxes but are kept
  and compared correctly.

## Build from source

You need a Mac with **Go 1.26** and the **Xcode command line tools**.

```bash
git clone https://github.com/saucon/YamCheck.git
cd YamCheck
make run
```

| Command | What it does |
|---|---|
| `make run` | Build, sign and open `dist/YamCheck.app` |
| `make dmg` | Build `dist/YamCheck.dmg` for installing |
| `make verify` | Show signature and entitlements of the built app |
| `make test` | Run the tests with the race detector |
| `make check` | Format, vet, staticcheck, gosec |
| `make generate` | Regenerate the dependency wiring |

- The build targets the processor type of your Mac and is signed ad hoc, so other Macs block it
  until it is allowed in **Privacy & Security**.
- Always start the app bundle. The bare binary has no sandbox, and the footer says so in red.
