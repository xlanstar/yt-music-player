package catalog

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"
)

func TestPlaceholderSourceAlbum(t *testing.T) {
	src := NewPlaceholderSource(0)
	album, tracks, err := src.Album(t.Context(), "velvet-static")
	if err != nil || album.Title != "Velvet Static" {
		t.Fatalf("album %+v, err %v", album, err)
	}
	want := Placeholder().AlbumTracks("velvet-static")
	if len(tracks) == 0 || !slices.Equal(tracks, want) {
		t.Errorf("tracks %v, want %v", tracks, want)
	}
}

func TestPlaceholderSourcePlaylist(t *testing.T) {
	src := NewPlaceholderSource(0)
	playlist, songs, err := src.Playlist(t.Context(), "late-night-drive")
	if err != nil || playlist.Name != "Late Night Drive" {
		t.Fatalf("playlist %+v, err %v", playlist, err)
	}
	if len(songs) != len(playlist.Songs) || songs[0].ID != playlist.Songs[0] {
		t.Errorf("songs %v for IDs %v", songs, playlist.Songs)
	}
	// Changes by a caller must not reach the source.
	playlist.Songs[0] = "changed"
	again, _, _ := src.Playlist(t.Context(), "late-night-drive")
	if again.Songs[0] == "changed" {
		t.Error("the source shares its playlist's songs with callers")
	}
}

func TestPlaceholderSourceSearch(t *testing.T) {
	src := NewPlaceholderSource(0)
	results, err := src.Search(t.Context(), "  ORBIT ")
	if err != nil {
		t.Fatal(err)
	}
	var songs, albums []string
	for _, song := range results.Songs {
		songs = append(songs, song.ID)
	}
	for _, album := range results.Albums {
		albums = append(albums, album.ID)
	}
	if want := []string{"gravity-well", "weightless"}; !slices.Equal(songs, want) {
		t.Errorf("songs %q, want %q", songs, want)
	}
	if want := []string{"low-orbit"}; !slices.Equal(albums, want) {
		t.Errorf("albums %q, want %q", albums, want)
	}
	if len(results.Artists) != 1 || results.Artists[0].ID != "orbit-kids" {
		t.Errorf("artists %+v, want Orbit Kids", results.Artists)
	}
	for _, query := range []string{"   ", "zzz"} {
		if results, err := src.Search(t.Context(), query); err != nil || !results.IsEmpty() {
			t.Errorf("%q found %+v, err %v", query, results, err)
		}
	}
}

func TestPlaceholderSourceHome(t *testing.T) {
	src := NewPlaceholderSource(0)
	home, err := src.Home(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var titles []string
	for _, shelf := range home.Shelves {
		titles = append(titles, shelf.Title)
	}
	want := []string{"Quick picks", "Albums for you", "Mixed for you", "Artists you love"}
	if !slices.Equal(titles, want) {
		t.Fatalf("shelves %q, want %q", titles, want)
	}
	for i, kind := range []ItemKind{ItemSong, ItemAlbum, ItemPlaylist, ItemArtist} {
		shelf := home.Shelves[i]
		if len(shelf.Items) == 0 {
			t.Errorf("%s is empty", shelf.Title)
		}
		for _, item := range shelf.Items {
			if item.Kind != kind {
				t.Errorf("%s has an item of kind %d, want %d", shelf.Title, item.Kind, kind)
			}
		}
	}
	// Like YouTube Music's feed, mixes come without songs but open as playlists.
	for _, item := range home.Shelves[2].Items {
		mix := item.Playlist
		if mix.Songs != nil {
			t.Errorf("mix %q lists its songs", mix.ID)
		}
		opened, songs, err := src.Playlist(t.Context(), mix.ID)
		if err != nil || opened.Name != mix.Name || len(songs) == 0 || len(songs) != len(opened.Songs) {
			t.Errorf("mix %q opens as %+v with %d songs, err %v", mix.ID, opened, len(songs), err)
		}
	}
}

// Each mood of Home and Explore has shelves of its own, and only there.
func TestPlaceholderSourceMood(t *testing.T) {
	src := NewPlaceholderSource(0)
	home, _ := src.Home(t.Context())
	explore, _ := src.Explore(t.Context())
	first := map[string]bool{}
	for page, moods := range map[MoodPage][]Mood{MoodHome: home.Moods, MoodExplore: explore.Moods} {
		if len(moods) == 0 {
			t.Fatalf("page %d has no moods", page)
		}
		for _, mood := range moods {
			shelves, err := src.Mood(t.Context(), page, mood.ID)
			if err != nil || len(shelves) != 2 || len(shelves[0].Items) == 0 || shelves[0].Items[0].Playlist.Songs != nil {
				t.Fatalf("mood %q of page %d: %+v, %v", mood.ID, page, shelves, err)
			}
			first[shelves[1].Items[0].Song.ID] = true
		}
	}
	if len(first) < 2 {
		t.Error("every mood has the same songs")
	}
	if _, err := src.Mood(t.Context(), MoodHome, explore.Moods[len(explore.Moods)-1].ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("a mood of Explore's on Home: %v", err)
	}
}

func TestPlaceholderSourceExplore(t *testing.T) {
	src := NewPlaceholderSource(0)
	explore, err := src.Explore(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	isEmpty := len(explore.NewReleases) == 0 || len(explore.Moods) == 0
	if isEmpty || len(explore.Trending) != len(placeholderTrending()) {
		t.Fatalf("explore %+v", explore)
	}
	seen := map[string]bool{}
	for _, mood := range explore.Moods {
		if mood.ID == "" || seen[mood.ID] {
			t.Errorf("mood %q has a missing or repeated ID %q", mood.Name, mood.ID)
		}
		seen[mood.ID] = true
	}
	if explore.Trending[0].ID != placeholderTrending()[0] {
		t.Errorf("trending starts with %q", explore.Trending[0].ID)
	}
	// Changes by a caller must not reach the source.
	explore.NewReleases[0].Title = "changed"
	again, _ := src.Explore(t.Context())
	if again.NewReleases[0].Title == "changed" {
		t.Error("the source shares its albums with callers")
	}
}

func TestPlaceholderSourceArtist(t *testing.T) {
	src := NewPlaceholderSource(0)
	page, err := src.Artist(t.Context(), "mara-holt")
	if err != nil {
		t.Fatal(err)
	}
	a := page.Artist
	if a.ID != "mara-holt" || a.Name != "Mara Holt" || a.Art != "northbound" || page.Subscribers == "" {
		t.Errorf("artist %+v, %q subscribers", a, page.Subscribers)
	}
	var songs []string
	for _, s := range page.Songs {
		songs = append(songs, s.ID)
	}
	if want := []string{"northern-lines", "pale-blue-hour"}; !slices.Equal(songs, want) {
		t.Errorf("songs %q, want %q", songs, want)
	}
	if len(page.Albums) != 1 || page.Albums[0].ID != "northbound" || len(page.Singles) != 0 {
		t.Errorf("albums %+v, singles %+v", page.Albums, page.Singles)
	}
	isSelf := func(a Artist) bool { return a.ID == "mara-holt" }
	if len(page.Related) != relatedArtists || slices.ContainsFunc(page.Related, isSelf) {
		t.Errorf("related %+v", page.Related)
	}
	// An EP is among the singles; an artist of songs alone has a page too.
	orbit, err := src.Artist(t.Context(), "orbit-kids")
	if err != nil || len(orbit.Singles) != 1 || len(orbit.Albums) != 0 {
		t.Errorf("Orbit Kids: %+v, %v", orbit, err)
	}
	ash, err := src.Artist(t.Context(), "ash-wilder")
	if err != nil || ash.Artist.Name != "Ash Wilder" || len(ash.Songs) != 1 {
		t.Errorf("Ash Wilder: %+v, %v", ash, err)
	}
}

func TestPlaceholderSourceNotFound(t *testing.T) {
	src := NewPlaceholderSource(0)
	if _, err := src.Artist(t.Context(), "nope"); !errors.Is(err, ErrNotFound) {
		t.Errorf("artist err %v, want ErrNotFound", err)
	}
	if _, _, err := src.Album(t.Context(), "nope"); !errors.Is(err, ErrNotFound) {
		t.Errorf("album err %v, want ErrNotFound", err)
	}
	if _, _, err := src.Playlist(t.Context(), "nope"); !errors.Is(err, ErrNotFound) {
		t.Errorf("playlist err %v, want ErrNotFound", err)
	}
}

func TestPlaceholderSourceLyrics(t *testing.T) {
	src := NewPlaceholderSource(0)
	lyrics, err := src.Lyrics(t.Context(), "midnight-arcade")
	if err != nil || !lyrics.IsTimed || len(lyrics.Lines) == 0 || lyrics.Source == "" {
		t.Fatalf("lyrics %+v, err %v", lyrics, err)
	}
	// Changes by a caller must not reach the source.
	lyrics.Lines[0].Text = "changed"
	if again, _ := src.Lyrics(t.Context(), "midnight-arcade"); again.Lines[0].Text == "changed" {
		t.Error("the source shares its lyrics' lines with callers")
	}
	if none, err := src.Lyrics(t.Context(), "copperhead"); err != nil || len(none.Lines) != 0 {
		t.Errorf("a song without lyrics: %+v, %v", none, err)
	}
	if _, err := src.Lyrics(t.Context(), "missing"); !errors.Is(err, ErrNotFound) {
		t.Errorf("an unknown song: err %v, want ErrNotFound", err)
	}
}

func TestPlaceholderSourceDelayHonorsContext(t *testing.T) {
	src := NewPlaceholderSource(time.Hour)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	start := time.Now()
	if _, err := src.Search(ctx, "orbit"); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("err %v, want the context's", err)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Errorf("returned after %v, not when the context ended", elapsed)
	}

	// A canceled request fails even without a delay.
	ctx, cancel = context.WithCancel(t.Context())
	cancel()
	if _, _, err := NewPlaceholderSource(0).Album(ctx, "velvet-static"); !errors.Is(err, context.Canceled) {
		t.Errorf("err %v, want context.Canceled", err)
	}
	if _, err := NewPlaceholderSource(0).Home(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("home err %v, want context.Canceled", err)
	}
	if _, err := NewPlaceholderSource(0).Explore(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("explore err %v, want context.Canceled", err)
	}

	results, err := NewPlaceholderSource(time.Millisecond).Search(t.Context(), "orbit")
	if err != nil || results.IsEmpty() {
		t.Errorf("delayed search %+v, err %v", results, err)
	}
}

// Meaningful only with -race.
func TestPlaceholderSourceConcurrent(t *testing.T) {
	src := NewPlaceholderSource(0)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 50 {
				if _, err := src.Search(t.Context(), "lumen"); err != nil {
					t.Error(err)
				}
				if _, _, err := src.Album(t.Context(), "low-orbit"); err != nil {
					t.Error(err)
				}
				if _, _, err := src.Playlist(t.Context(), "deep-focus"); err != nil {
					t.Error(err)
				}
				if _, err := src.Home(t.Context()); err != nil {
					t.Error(err)
				}
				if _, err := src.Explore(t.Context()); err != nil {
					t.Error(err)
				}
			}
		})
	}
	wg.Wait()
}

func TestPlaceholderSourceAccount(t *testing.T) {
	account, err := NewPlaceholderSource(0).Account(t.Context())
	if err != nil || account.Name != "Lan" {
		t.Fatalf("account %+v, err %v", account, err)
	}
	if _, ok := Source(NewPlaceholderSource(0)).(Accounts); ok {
		t.Error("the placeholder offers to sign in, though it is never signed out")
	}
}

func TestPlaceholderSourceLibrary(t *testing.T) {
	src := NewPlaceholderSource(0)
	library, err := src.Library(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	c := Placeholder()
	if len(library.Playlists) != len(c.LibraryPlaylists()) || library.Playlists[0].ID != "late-night-drive" {
		t.Errorf("playlists %v", library.Playlists)
	}
	for _, playlist := range library.Playlists {
		if slices.ContainsFunc(placeholderMixes(), func(mix Playlist) bool { return mix.ID == playlist.ID }) {
			t.Errorf("mix %q in the library", playlist.ID)
		}
	}
	hasSongs := len(library.Songs) == len(c.Songs)
	hasAlbums := len(library.Albums) == len(c.Albums)
	hasArtists := len(library.Artists) == len(AlbumArtists(c.Albums))
	if !hasSongs || !hasAlbums || !hasArtists {
		t.Errorf("%d songs, %d albums, %d artists", len(library.Songs), len(library.Albums), len(library.Artists))
	}
	// Changes by a caller must not reach the source.
	library.Playlists[0].Songs[0] = "changed"
	library.Artists[0].Name = "changed"
	again, _ := src.Library(t.Context())
	if again.Playlists[0].Songs[0] == "changed" || again.Artists[0].Name == "changed" {
		t.Error("the source shares its library with callers")
	}
}

func TestPlaceholderSourceLikes(t *testing.T) {
	src := NewPlaceholderSource(0)
	liked := func() []string {
		t.Helper()
		playlist, songs, err := src.Playlist(t.Context(), LikedID)
		if err != nil || playlist.ID != LikedID || len(songs) != len(playlist.Songs) {
			t.Fatalf("liked %+v with %d songs, err %v", playlist, len(songs), err)
		}
		return playlist.Songs
	}
	if got := liked(); !slices.Equal(got, PlaceholderLikes()) {
		t.Fatalf("likes %q, want %q", got, PlaceholderLikes())
	}
	if err := src.Like(t.Context(), "paper-moons", true); err != nil {
		t.Fatal(err)
	}
	if err := src.Like(t.Context(), "midnight-arcade", false); err != nil {
		t.Fatal(err)
	}
	want := []string{"paper-moons", "gravity-well", "radio-sunset", "3-am-thoughts"}
	if got := liked(); !slices.Equal(got, want) {
		t.Errorf("likes %q, want %q", got, want)
	}
	// Changes by a caller must not reach the source.
	liked()[0] = "changed"
	if liked()[0] != "paper-moons" {
		t.Error("the source shares its likes with callers")
	}
	if err := src.Like(t.Context(), "nope", true); !errors.Is(err, ErrNotFound) {
		t.Errorf("liking an unknown song: %v", err)
	}
	err := NewPlaceholderSource(time.Hour).Like(canceled(t), "paper-moons", true)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("a canceled like: %v", err)
	}
}

func TestPlaceholderSourcePlaylistEdits(t *testing.T) {
	src := NewPlaceholderSource(0)
	ctx := t.Context()
	created, err := src.CreatePlaylist(ctx, "Road Trip", PrivacyPrivate, "ember")
	if err != nil || !created.Editable || created.Owner != placeholderUser || created.Songs != nil {
		t.Fatalf("created %+v, %v", created, err)
	}
	entry, err := src.AddToPlaylist(ctx, created.ID, "rewind")
	if err != nil {
		t.Fatal(err)
	}
	library, _ := src.Library(ctx)
	if library.Playlists[0].ID != created.ID {
		t.Errorf("library starts with %q, want the playlist created", library.Playlists[0].ID)
	}
	got, songs, err := src.Playlist(ctx, created.ID)
	if err != nil || !slices.Equal(got.Songs, []string{"ember", "rewind"}) || len(songs) != 2 || got.EntryIDs[1] != entry {
		t.Fatalf("playlist %+v, %v", got, err)
	}
	if err := src.RemoveFromPlaylist(ctx, created.ID, "ember", got.EntryIDs[0]); err != nil {
		t.Fatal(err)
	}
	if got, _, _ := src.Playlist(ctx, created.ID); !slices.Equal(got.Songs, []string{"rewind"}) {
		t.Errorf("after removing: %q", got.Songs)
	}

	// Without a song, a playlist is empty until one is added.
	empty, err := src.CreatePlaylist(ctx, "Later", PrivacyPrivate, "")
	if err != nil {
		t.Fatal(err)
	}
	if got, songs, err := src.Playlist(ctx, empty.ID); err != nil || len(got.Songs)+len(got.EntryIDs)+len(songs) != 0 {
		t.Errorf("empty playlist %+v, %v", got, err)
	}
	if _, err := src.AddToPlaylist(ctx, empty.ID, "ember"); err != nil {
		t.Error(err)
	}
	if got, _, _ := src.Playlist(ctx, empty.ID); !slices.Equal(got.Songs, []string{"ember"}) || len(got.EntryIDs) != 1 {
		t.Errorf("after adding to the empty playlist: %+v", got)
	}

	// Another's playlist, an unknown song or entry, and no name fail.
	if _, err := src.AddToPlaylist(ctx, "indie-discoveries", "ember"); err == nil {
		t.Error("added to another's playlist")
	}
	if _, err := src.AddToPlaylist(ctx, created.ID, "rewind"); !errors.Is(err, ErrInPlaylist) {
		t.Errorf("adding a song again: %v", err)
	}
	if _, err := src.AddToPlaylist(ctx, "deep-focus", "nope"); !errors.Is(err, ErrNotFound) {
		t.Errorf("adding an unknown song: %v", err)
	}
	if err := src.RemoveFromPlaylist(ctx, "deep-focus", "ember", "deep-focus/0"); !errors.Is(err, ErrNotFound) {
		t.Errorf("removing another song's entry: %v", err)
	}
	if _, err := src.CreatePlaylist(ctx, " ", PrivacyPrivate, "ember"); err == nil {
		t.Error("created a playlist without a name")
	}
	if _, err := src.CreatePlaylist(ctx, "Mix", PrivacyPrivate, "nope"); !errors.Is(err, ErrNotFound) {
		t.Errorf("creating one with an unknown song: %v", err)
	}
}

func TestPlaceholderSourceLibraryEdits(t *testing.T) {
	src := NewPlaceholderSource(0)
	ctx := t.Context()
	saved := func() (albums, playlists []string) {
		lib, err := src.Library(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, al := range lib.Albums {
			albums = append(albums, al.ID)
		}
		for _, pl := range lib.Playlists {
			playlists = append(playlists, pl.ID)
		}
		return albums, playlists
	}
	albums, playlists := saved()
	const album, playlist, mix = "paper-moons", "indie-discoveries", "supermix"
	if err := errors.Join(src.SaveAlbum(ctx, album, false), src.SavePlaylist(ctx, playlist, false)); err != nil {
		t.Fatal(err)
	}
	gotAlbums, gotPlaylists := saved()
	if len(gotAlbums) != len(albums)-1 || slices.Contains(gotAlbums, album) ||
		len(gotPlaylists) != len(playlists)-1 || slices.Contains(gotPlaylists, playlist) {
		t.Errorf("after removing: albums %q, playlists %q", gotAlbums, gotPlaylists)
	}
	// Saved, twice too, they go first, once.
	if err := errors.Join(src.SaveAlbum(ctx, album, true), src.SaveAlbum(ctx, album, true), src.SavePlaylist(ctx, mix, true)); err != nil {
		t.Fatal(err)
	}
	gotAlbums, gotPlaylists = saved()
	if len(gotAlbums) != len(albums) || gotAlbums[0] != album || len(gotPlaylists) != len(playlists) || gotPlaylists[0] != mix {
		t.Errorf("after saving: albums %q, playlists %q", gotAlbums, gotPlaylists)
	}
	if err := src.SaveAlbum(ctx, "nope", true); !errors.Is(err, ErrNotFound) {
		t.Errorf("an unknown album: %v", err)
	}
	if err := src.SavePlaylist(ctx, "nope", true); !errors.Is(err, ErrNotFound) {
		t.Errorf("an unknown playlist: %v", err)
	}
	if err := src.SavePlaylist(ctx, "late-night-drive", false); err == nil {
		t.Error("took out the user's own playlist")
	}
}

func TestPlaceholderSourceConcurrentLikes(t *testing.T) {
	src := NewPlaceholderSource(0)
	songs := Placeholder().SongIDs()
	var wg sync.WaitGroup
	for _, id := range songs {
		wg.Go(func() {
			if err := src.Like(t.Context(), id, true); err != nil {
				t.Error(err)
			}
		})
		wg.Go(func() {
			if _, _, err := src.Playlist(t.Context(), LikedID); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	liked, _, _ := src.Playlist(t.Context(), LikedID)
	if len(liked.Songs) != len(songs) {
		t.Errorf("%d liked, want every one of %d", len(liked.Songs), len(songs))
	}
}

func canceled(t *testing.T) context.Context {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	return ctx
}
