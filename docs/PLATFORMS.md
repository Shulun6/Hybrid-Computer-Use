# Native Platforms: Linux (AT-SPI2), macOS (AXUIElement), Windows (UI Automation)

The public MCP surface is always `AX` and `GUI`. The binary selects its
backend at compile time; an unsupported OS fails explicitly. No platform
selection parameter is exposed to the model.

| OS | Native implementation | Runtime requirements |
| --- | --- | --- |
| Linux | Embedded Python, AT-SPI2, X11 | Signed-in X11 session and the packages in [Computer Use MCP](MCP.md#desktop-runtime); the provider switches accessibility on, and applications started before it may need a restart ([details](MCP.md#accessibility-on-linux)) |
| macOS | Swift, AXUIElement, CoreGraphics, ScreenCaptureKit | macOS 14+, graphical login, Accessibility and Screen Recording consent |
| Windows | C#/.NET 8, FlaUI UIA3 5.0, Win32 | Unlocked interactive session, compatible target integrity level |

The Linux provider is evaluated on OSWorld 1.0, OSWorld 2.0 and WeaveBench,
the macOS provider on MacAgentBench, and the Windows provider on Windows
Agent Arena. The OSWorld harness in this repository uses Linux guests; the
native macOS and Windows providers control a local desktop.

On Windows, the MCP starts its native provider and process-status command with
`CREATE_NO_WINDOW`. Each background launch sets this flag because the launcher's
console settings do not apply automatically to descendants. The MCP client is
responsible for starting the MCP itself without an unwanted console window.

| OS | Checked in CI | Not checked in CI |
| --- | --- | --- |
| Linux | Go tests, race tests of both native transports, provider tests with PyGObject | Desktop input; OSWorld guest runs cover it |
| macOS | Swift unit tests, `GOOS=darwin go vet`, package build, MCP smoke test | Permissions and desktop input |
| Windows | .NET protocol and policy tests, `GOOS=windows go vet`, package build, MCP smoke test | Session, integrity level and desktop input |

## AX selection and editable controls

The shared AX interface accepts `select`; native capabilities determine which
ranges can be selected and verified.

| Provider | Implemented selection | Readback |
| --- | --- | --- |
| macOS | All text or one unique text match within one element with a writable AX selection range | Exact UTF-16 range, selected text, and unchanged source text |
| Windows | All text or one unique match in a UIA TextPattern control; one SelectionItem | Complete selection, text range endpoints and text, or the selected item |

Both providers reject cross-element ranges before input. Duplicate or missing
text also fails before selection. After a selection write, failed readback
reports that input may have changed the selection; do not retry blindly.

Windows selection readback proves the UIA selection state. It does not prove
that an application received a selection-change callback or updated its own
cached selection. Verify the resulting application state before relying on
that callback. A native WinForms ListBox test exposed this distinction.

The Linux composite-control `editTarget` identity has no native mapping on
these providers. They validate its wire format and reject its use before input.
Use a current ref for the native editable field. Ordinary native field editing
continues through each provider's existing text and value interfaces.

Every provider scales GUI screenshots to fit within 1366x768 and maps
coordinates back to the native desktop per axis. Each provider checks the
layout before coordinate input. macOS ordered keyboard input accepts up to 64
steps, matching the Go core.

## macOS

Install Go 1.22+, Swift 6.2+ and the macOS SDK, then from the repository root:

```bash
make build-macos
artifacts/macos/computer-use doctor
python3 scripts/smoke-mcp.py artifacts/macos/computer-use
```

Keep `ComputerUseProvider.app` beside `computer-use`. The build script uses
the repository `VERSION` and signs the provider bundle for local execution.
Local signing is not notarization or a distribution signing identity. Replacing
or moving the bundle may require renewing its permissions in System Settings.
Grant Accessibility and Screen Recording to the native provider. Launch from
the signed-in user's session, not a headless service account.
The provider's bundle identifier is `org.computer-use.provider.v2`. Upgrading
from a bundle with a different identifier changes its macOS permission identity;
grant permissions to the new bundle rather than assuming an old grant applies.

Permission diagnostics use the current provider process's non-prompting AX and
CoreGraphics checks. An old TCC database grant cannot override a runtime denial.
After replacing a signed bundle, grant access to the current provider and restart
it before checking permissions again.

A host that directly spawns the macOS stdio server can set
`COMPUTER_USE_MACOS_OWNER_PID` to its own PID. The server checks its parent at
startup and exits on reparenting. The LaunchServices provider watches its own
socket independently and exits after a short cleanup grace period if the
connection is lost while an operation is blocked. Exit alone does not confirm
input release or the effect of a request.

GUI typing snapshots all pasteboard formats before changing the clipboard.
A first-action snapshot failure reports `runtime_error` with the versioned
`pasteboard_snapshot_unavailable` failure and `rejected_before_input` proof.
A later failure cannot make that claim for the batch. Keyboard chords allocate
their release events before posting. A failed click release gets one cleanup
attempt without repeating a press or running the rest of the sequence.

The provider uses a private local socket and retains native object identity
within its process generation. A reset invalidates that continuity. Do not
reuse refs from an earlier MCP session or retry an uncertain mutation blindly.

App discovery includes window titles and identities for AX window waits.
Incomplete enumeration or failed title reads return an error, so missing
evidence cannot prove that a window closed. Windows without a unique native
handle remain visible by title but do not receive actionable window refs.

Closing the last document can remove the window before final capture. If the
provider cannot verify the result, it reports `effect_unknown` and stops the
batch. This does not establish that the close failed; inspect the current
desktop before deciding what to do next.

Some window and input operations use Apple's private SkyLight SPI from the
installed macOS system framework. No Apple framework is bundled. These
interfaces are not a public compatibility contract and can change between
macOS releases.

## Windows

Install Go 1.22+, the .NET 8 SDK, PowerShell 7+, Python 3 and LLVM.
The input acknowledgement helper uses `clang`, `llvm-dlltool` and `lld-link`.
Windows PowerShell 5.1 is not supported; installing the .NET SDK does not
upgrade PowerShell.
From the repository root (`make build-windows` runs the same script):

```powershell
pwsh -NoProfile -File ./computer-use/native/windows/build.ps1 -OutputDirectory "$PWD/artifacts/windows"
./artifacts/windows/computer-use.exe doctor
python scripts/smoke-mcp.py artifacts/windows/computer-use.exe
```

Keep `computer-use-windows-provider.exe` and `computer-use-input-ack.dll`
beside `computer-use.exe`. The package includes the .NET runtime.
The provider runs under the MCP user's account and integrity
level. It does not bypass UAC, secure desktops, or session isolation. UIA
visibility reported by the application can differ from visible pixels;
reobserve instead of forcing a stale or offscreen semantic target.

Add `sdk/python` to `PYTHONPATH` separately; the native package provides only
the CLI and provider. Root `pip install .` neither builds them nor installs
`hcu_sdk`. The CLI/SDK daemon requires Windows AF_UNIX support, available in
Windows 10 1803+ and Windows 11. See [Code entry points](CODE.md#python-sdk)
for endpoints and startup. Sync and async clients can start the daemon or
connect to a manually started `computer-use serve`. Windows ACL checks
protect its private directory; POSIX permission bits do not replace them.

Text input sends synchronous Unicode window messages without using the
clipboard. Standard Unicode Edit and RichEdit controls, including their
Windows Forms wrappers, receive selection-replacement messages. Other
Unicode windows receive character messages. Receivers can ignore a message;
a successful return does not verify accepted text. Observe the result.

Tabs remain literal text. CR, LF and CRLF each represent one line break.
Standard read-only controls reject text before input. Standard single-line
controls reject text containing a line break before sending any prefix.
A text operation has a 15-second total budget and a 5-second per-message
limit. A timeout preserves the uncertain UTF-16 span and message counts in
`text_delivery`; do not replay the text automatically.

Windows mixed batches confirm that the original receiver processed earlier
mouse and keyboard input before sending synchronous text. This confirmation
requires the receiver process and provider to use the same native architecture.
The input acknowledgement DLL must remain beside the provider.

If confirmation fails, the batch stops before later actions. Earlier input
remains reported as emitted, with an unknown effect. Observe current focus and
selection before continuing; do not replay earlier input. A wait or screenshot
alone does not confirm queue processing. The confirmation establishes input
order; observe the application to verify its result. `keypress` sends real
key-down and key-up events.

Document `set_value` selects the full range through UIA TextPattern before
replacing it. This selection is part of the requested replacement, not a
substitute for a caller's keypress. If later text fails, the selected range
can already have changed. Observe before recovery.

GUI scroll deltas send one wheel notch per 100 units, and at least one notch
for any non-zero delta, as on Linux. A single-character key must be an ASCII
letter, digit or US-layout punctuation key. Other characters, such as `!` or
`é`, are rejected before any input in the batch; enter them with `type`.

An observation reads the window tree for at most 15 seconds. A larger tree,
such as a LibreOffice Calc window, returns the part read so far with partial
coverage instead of an error. Controls in the unread part are not
addressable; use `find`, a subtree root, or GUI for them.

LibreOffice draws its controls with its own toolkit, VCL, and loads the
Windows accessibility bridge only when its process asks for it. Some
releases, including 24.8, need `SAL_FORCE_IACCESSIBLE2=1` in the environment
of the LibreOffice process; without it a window exposes only its title bar.
LibreOffice 25.2 exposes its controls without the variable. The provider
cannot change the environment of a running application, so
`AX {"mode":"apps"}` and observe name such a window and the restart that fixes
it. To enable the bridge:

1. Set the variable for your account: `setx SAL_FORCE_IACCESSIBLE2 1`.
2. Quit every LibreOffice window, including the Quickstarter in the
   notification area, because a running instance keeps its environment.
3. Start LibreOffice again from the Start menu or from a new shell.

In LibreOffice Calc, a sheet lists its cells over the whole sheet row by
row (24.8) or not at all (25.2), so the provider reads the cells in view by
hit test, one per cell. Cells that hold a value and the cell under the
cursor get refs; the other cells in view are summarized as `/empty-cells`.
After a click or value on a cell, or text, an edit key or a cursor key in
the sheet, the provider reads only the window root, the formula bar, the
sheet, and the cells that hold a value or the cursor. The result notes that
the other controls and the empty cells are as last observed; `observe`
reads them all again.

An uncertain focus or pointer preparation failure is different from a stale
target. The requested input may be known not to have been emitted while a
queued focus request can still change the desktop later. Honor an explicit
stop response: do not replay, automatically observe, or continue the batch.
A fresh screenshot or restarting the MCP process does not prove that a pending
operating-system request has settled. Stop desktop automation and report the
uncertainty for operator recovery.

## Start a session

Run `computer-use doctor` as the signed-in desktop user, then configure the
client as described in [Computer Use MCP](MCP.md). Start with an AX application
observation or a GUI screenshot. Use only refs from the current session and
coordinates from the latest GUI screenshot.

AX readback describes provider-visible state. Verify saved files through the
application or filesystem when persistence is required.
