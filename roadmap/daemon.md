# The background player: not done

What [docs/daemon.md](../docs/daemon.md) does not yet cover. Headings follow it; once done, move the part there, written as it is.

## Known limitations

Still to check on real installs:

- headphone and Bluetooth media buttons (keyboard media keys work);
- loudness heard turned down on a loud song beside a quiet one, the same volume set (the player response's per-format `loudnessDb` is checked, the sound is not);
- the macOS output (`speaker`) through Bluetooth and AirPlay, whose start may take longer than its 3 s of patience, a device unplugged or switched mid-song, and sleep (checked on built-in speakers only);
- songs following one another without a gap on Linux and Windows (measured on macOS only, `TestLiveGap`);
- Linux playback on real PulseAudio or PipeWire; the cover in GNOME's, KDE's and Quickshell's player controls, and `file://` copies for those that load only local covers; the whole Windows path, windowless ytmd and WASAPI included;
- Windows' media controls: the overlay and lock screen showing the song, its cover from its URL and its progress, moving between updates but not while a song loads or buffers (published as Playing, without `PlaybackRate`); the media keys, Stop, and seeking there; the app's name and icon on Windows 10; logout and shutdown with the hidden window open;
- AF_UNIX on Windows 10 and 11, with a Chinese user name in the path;
- updating Windows while `ytmd.exe` plays and `ytm.exe` runs, and running the installer again then;
- `YT Music Player Helper.app` absent from Spotlight and Launchpad, its name and icon in Now Playing; App Nap of a paused ytmd started by launchd;
- focus, Ctrl+C, arrow keys, leaving the alt screen and the cursor in Windows Terminal and conhost, and a paused TUI waking nothing there (measured on macOS only);
- editing playlists on a real account, whose fixtures are hand-written: adding a song from a row's menu and the panel's, making a playlist of each privacy, removing a song from its page;
- what `ytmusic` reads there: the library's cards of the account's own playlists offering to delete them (`Record/library` logs how many, [commands.md](../docs/commands.md)), `playlistSetVideoId` on their rows, the answer to adding a song already there, and a 403, not a sign-out, for another's playlist;
- saving to the library on a real account, never tried: albums and playlists saved and taken out show so on music.youtube.com and after a refetch; a saved album's card has its page's ID; saving again, a mix (`RD…`), and an album no track of which plays;
- moods signed in (recorded signed out only): Home's chips, whose Podcasts may have another number, and their shelves; every mood and genre of Explore's showing some, as ytmusicapi also reads an immersive carousel there, which is not parsed;
- search suggestions signed in (recorded signed out only): past searches, read from the `historySuggestionRenderer` ytmusicapi describes, whose fixture is hand-written;
- the library, Liked music and playlists of a real account in Chinese and Japanese, whose fixtures are English: kinds, years and owners read right, and deleted songs, known by an English title, are left out;
- the sign-in window with Google on each system (WKWebView, WebView2, WebKitGTK): two-step verification, passkeys, a brand account, and whether Google refuses the web view; `ytm login` starting the app beside it while the app runs.
