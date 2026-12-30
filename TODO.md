# p2pRemote TODO

- [x] **Copy files and folders in both directions.** Use **Files** in the browser toolbar. Choose the remote destination before sending or open the download picker on demand. Download files individually and folders as streamed ZIP archives.
- [x] **Shorter private links.** New invitations use a compact fragment. Existing links remain compatible. Use **Copy link** in the host dialog.
- [ ] **System share action.** Add a native **Share link** action if the desktop provides a compatible system share dialog that can handle the invitation without exposing it.
- [x] **Show connection progress when opening an invitation.** Display a short status while the viewer connects and waits for the first desktop frame. Use meaningful phases such as **Connecting to the host** and **Waiting for the desktop**, with an indeterminate indicator where the duration is unknown. Show a clear retry message if the connection times out. Hide the status as soon as the desktop appears and keep invalid invitations on the existing blank screen.
