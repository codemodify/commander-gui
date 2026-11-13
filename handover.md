# handover

commander-gui is one of commander's three UIs (desktop-ui, with the tray
icon). The four repositories are handed over together:
read `../commander/handover.md`, which covers commander, commander-gui,
commander-tui and commander-wui, and its rows in goframework's ledger,
`/home/user/go/src/goframework.io/app-requests.md`.

## where it stands
- 2026-11-13 (the owner's follow-ups): b3387f0, the Retry button's contract Extras says "not on the web" (the TUI keeps its Retry too). The tray takes commander's new logo (commander 6498fbb) and the folder-with-a-key sftp/ssh icons (commander 621855e) by name, unchanged here; TestTrayPictures, internal/panes and contract pass under -race. Details: ../commander/handover.md, "the owner's follow-ups, 2026-11-13".
- 2026-11-13, second round: 344d5c0, unpack's icon is commander's new `unpack` (4808d13: an archive with an arrow coming out). The tray's logo is the owner's own original art again (commander 589088b; the redraw was undone). The eight icons redrawn in their old shapes (d37f2e8) come by name. internal/panes, internal/features and contract pass under -race.
- 2026-11-13, third round: clone and stash are the owner's own original icons again (commander 88620a1: not Breeze, kept byte for byte). They draw through graphics-svg as they did before 7bb58de. internal/panes, internal/features and contract pass under -race.
