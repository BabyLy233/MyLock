package app

import (
	"bytes"
	"io"
	"math"
	"net/http"
	"sync"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/BabyLy233/mylock/internal/addons"
	"github.com/BabyLy233/mylock/internal/game"

	"github.com/BabyLy233/mylock/internal/config"
)

// cardStubApp is a mods page of one mod with both picture sizes recorded, and
// a picture cache that answers with a 530×424 one -- the size the site
// publishes a card-sized picture at.
func cardStubApp(t *testing.T, layout string) (*app, *ui.Tester) {
	t.Helper()
	a, install, profile, _ := profileApp(t)
	addMod(t, profile, "111", "a.vpk")
	a.modsLayout = layout
	a.library = map[string]config.ModInfo{
		"111": {Name: "Yamato Cyber", Thumb: address(1), ThumbLarge: address(2)},
	}
	a.thumbnails = stubImages(t, 530, 424)
	a.readMods(t, profile)
	tt := show(t, a, install, profile)
	tt.Frame()
	tt.Frame()
	settled(t, a.thumbnails)
	return a, &tt
}

// askedFor reports whether the cache was asked for the picture at the room a
// card draws it in.
func askedFor(im *images, address string, at box) bool {
	im.mu.Lock()
	defer im.mu.Unlock()
	return im.asked[picture{address: address, at: at.sharper()}]
}

// A card fills itself from the card-sized picture the site publishes, not from
// the 220-wide one that had to be drawn enlarged and soft.
func TestGridCardsDrawTheCardSizedPicture(t *testing.T) {
	a, _ := cardStubApp(t, modsLayoutGrid)

	if !askedFor(a.thumbnails, address(2), modCardPicture) {
		t.Error("the card did not ask for the card-sized picture")
	}
	if askedFor(a.thumbnails, address(1), modCardPicture) {
		t.Error("the card asked for the small picture as well")
	}
	// And it is the picture that arrived, not a stand-in.
	a.thumbnails.mu.Lock()
	bitmap := a.thumbnails.loaded[picture{address: address(2), at: modCardPicture.sharper()}]
	a.thumbnails.mu.Unlock()
	if bitmap == nil {
		t.Fatal("the card-sized picture never reached the card")
	}
}

// The list's row draws the same larger picture in its own, shorter room, so the
// row does not have to be redrawn at a new height to be sharp.
func TestListRowsDrawTheCardSizedPicture(t *testing.T) {
	a, _ := cardStubApp(t, modsLayoutList)

	if !askedFor(a.thumbnails, address(2), modPicture) {
		t.Error("the row did not ask for the card-sized picture")
	}
	if askedFor(a.thumbnails, address(1), modPicture) {
		t.Error("the row asked for the small picture as well")
	}
}

// A library written before the larger picture existed has only the small one,
// and every card draws that instead: softer, never missing.
func TestCardsFallBackToTheSmallPicture(t *testing.T) {
	a := newApp()
	install, profile := fakeGame(t)
	addMod(t, profile, "111", "a.vpk")
	a.modsLayout = modsLayoutGrid
	a.library = map[string]config.ModInfo{"111": {Name: "Yamato Cyber", Thumb: address(1)}}
	a.thumbnails = stubImages(t, 530, 424)
	mods, err := profile.Read()
	if err != nil {
		t.Fatal(err)
	}
	a.install, a.mods = install, mods
	tt := ui.NewTester(a.view, 1280, 800)
	tt.Frame()
	tt.Frame()
	settled(t, a.thumbnails)

	if !askedFor(a.thumbnails, address(1), modCardPicture) {
		t.Error("a card with no large picture did not fall back to the small one")
	}
}

// Every card shows its picture in the same 3:2 room, and the crops the same
// part of it: the site publishes 5:4, so a wider box takes the top and bottom
// off, and the top is what a hero's head and a title are in.
func TestCardPicturesShareOneShape(t *testing.T) {
	ratio := func(b box) float64 { return float64(b.W) / float64(b.H) }
	for _, tt := range []struct {
		name string
		at   box
	}{
		{"mods grid", modCardPicture},
		{"store", cardPicture},
		{"skins", skinPicture},
	} {
		if got := ratio(tt.at); math.Abs(got-1.5) > 0.01 {
			t.Errorf("the %s picture is %.3f:1 at %+v, want 3:2", tt.name, got, tt.at)
		}
	}
	// The list's row keeps its shorter shape, which is what a row of text is
	// as tall as; only the size it is fetched at changed.
	if modPicture.W != 160 || modPicture.H != 90 {
		t.Errorf("the list row's picture became %+v, want the 160×90 it was", modPicture)
	}
	// The crop starts near the top rather than in the middle.
	if cardObjectPosition.Y > 0.25 {
		t.Errorf("cards crop at y=%.2f, which is too far down to keep a head", cardObjectPosition.Y)
	}
}

// The skins and store cards grew with their picture and still fit the cell
// they are drawn in: nothing in them is cut off at the bottom.
func TestSkinAndStoreCardsFitTheirCell(t *testing.T) {
	a := newApp()
	a.thumbnails = stubImages(t, 530, 424)
	a.install = &game.Install{GamePath: t.TempDir()}
	a.mods = []addons.Mod{{ID: "111", Enabled: true, Shard: 1, Vpks: []string{"pak01_dir.vpk"}}}
	a.library = map[string]config.ModInfo{
		"111": {Name: "Yamato Cyber", Category: "Skins", Subcategory: "Yamato", Thumb: address(1), ThumbLarge: address(2)},
	}
	a.router.Push("/skins")
	tt := ui.NewTester(a.view, 1280, 800)
	tt.Frame()
	settled(t, a.thumbnails)
	tt.Frame()

	name := rightMost(t, tt, "Yamato Cyber")
	action := findRect(t, tt, "脱下 Yamato Cyber")
	// The picture ends a gap above the name, and the cell gives the rest of
	// its height to the name, the state and the buttons.
	pictureBottom := name.Y - 6
	if bottom := action.Y + action.H; bottom > pictureBottom+float32(skinCellHeight-skinPicture.H) {
		t.Errorf("the skin card's buttons end at y=%.0f, past the %d-tall cell its picture starts in",
			bottom, skinCellHeight)
	}
}

// rightMost is the box of the right-hand element with that name: the skins page
// names the chosen hero on the left and its card on the right.
func rightMost(t *testing.T, tt *ui.Tester, name string) ui.Rect {
	t.Helper()
	found := false
	var box ui.Rect
	for _, info := range tt.AccessAll() {
		if info.Name != name {
			continue
		}
		if !found || info.Bounds.X > box.X {
			box, found = info.Bounds, true
		}
	}
	if !found {
		t.Fatalf("%q is not shown: %q", name, tt.Texts())
	}
	return box
}

// largePictureAddress is the address derivation, and only for the shape the
// site actually publishes: one size prefix in front of a name that is a number,
// an underscore and the file's own name.
func TestLargePictureAddress(t *testing.T) {
	for _, tt := range []struct{ small, want string }{
		{
			"https://images.gamebanana.com/img/ss/mods/220-90_6988989395e38.jpg",
			"https://images.gamebanana.com/img/ss/mods/530-90_6988989395e38.jpg",
		},
		{
			"https://images.gamebanana.com/img/ss/mods/220-100_abc.png",
			"https://images.gamebanana.com/img/ss/mods/530-100_abc.png",
		},
		// Not the shape the site publishes: nothing is guessed.
		{"https://images.gamebanana.com/img/ss/mods/640-90_abc.jpg", ""},
		{"https://images.gamebanana.com/img/ss/mods/220-abc.jpg", ""},
		{"https://images.gamebanana.com/img/ss/mods/220-90", ""},
		{"https://images.gamebanana.com/img/ss/mods/220_90_abc.jpg", ""},
		{"https://images.gamebanana.com/img/ss/mods/thumb.jpg", ""},
		{"", ""},
	} {
		if got := largePictureAddress(tt.small); got != tt.want {
			t.Errorf("largePictureAddress(%q) = %q, want %q", tt.small, got, tt.want)
		}
	}
}

// siteStub answers every picture with one image, except the addresses it is
// told are missing, and counts what it was asked for.
type siteStub struct {
	missing map[string]bool
	body    []byte

	mu   sync.Mutex
	hits map[string]int
}

func (s *siteStub) RoundTrip(req *http.Request) (*http.Response, error) {
	url := req.URL.String()
	s.mu.Lock()
	if s.hits == nil {
		s.hits = map[string]int{}
	}
	s.hits[url]++
	missing := s.missing[url]
	s.mu.Unlock()
	if missing {
		return &http.Response{StatusCode: http.StatusNotFound,
			Body: io.NopCloser(bytes.NewReader(nil)), Header: http.Header{}}, nil
	}
	return &http.Response{StatusCode: http.StatusOK,
		Body: io.NopCloser(bytes.NewReader(s.body)), Header: http.Header{}}, nil
}

func (s *siteStub) count(url string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.hits[url]
}

// smallOnlyApp is a mods page whose library predates the larger picture: its
// mod has only the 220-wide address, in the shape the site publishes.
func smallOnlyApp(t *testing.T, missingLarge bool) (*app, *siteStub, string, string, ui.Tester) {
	t.Helper()
	small := "https://images.gamebanana.com/img/ss/mods/220-90_abc.jpg"
	large := largePictureAddress(small)
	if large == "" {
		t.Fatalf("%q is not an address the derivation knows", small)
	}
	a, install, profile, _ := profileApp(t)
	addMod(t, profile, "111", "a.vpk")
	a.modsLayout = modsLayoutGrid
	a.library = map[string]config.ModInfo{"111": {Name: "Yamato Cyber", Thumb: small}}
	a.thumbnails = newImages()
	missing := map[string]bool{}
	if missingLarge {
		missing[large] = true
	}
	stub := &siteStub{missing: missing, body: jpegOf(t, 530, 424)}
	a.thumbnails.client = &http.Client{Transport: stub}
	a.readMods(t, profile)
	return a, stub, large, small, show(t, a, install, profile)
}

// A library written before the larger picture existed still gets one: the
// address is derived from the small one it has.
func TestAnOldLibraryAsksForTheDerivedPicture(t *testing.T) {
	a, stub, large, small, tt := smallOnlyApp(t, false)

	tt.Frame()
	tt.Frame()
	settled(t, a.thumbnails)

	if got := stub.count(large); got != 1 {
		t.Errorf("the card asked for the derived picture %d times, want once", got)
	}
	if got := stub.count(small); got != 0 {
		t.Errorf("the card asked for the small picture %d times as well", got)
	}
}

// When the derived address is not there, the card falls back to the small one
// it came from -- and does not keep asking the missing one.
func TestAMissingDerivedPictureFallsBackToTheSmallOne(t *testing.T) {
	a, stub, large, small, tt := smallOnlyApp(t, true)

	tt.Frame()
	tt.Frame()
	settled(t, a.thumbnails)
	// The failure is known now, so the next frame takes the small picture --
	// which itself takes a fetch.
	tt.Frame()
	settled(t, a.thumbnails)
	tt.Frame()

	if got := stub.count(small); got != 1 {
		t.Errorf("the card asked for the small picture %d times after the larger one failed, want once", got)
	}
	a.thumbnails.mu.Lock()
	drawn := a.thumbnails.loaded[picture{address: small, at: modCardPicture.sharper()}]
	a.thumbnails.mu.Unlock()
	if drawn == nil {
		t.Error("the card has no picture at all after the larger one failed")
	}

	// The failed address is not asked for again, however many frames are drawn.
	for range 5 {
		tt.Frame()
	}
	if got := stub.count(large); got != 1 {
		t.Errorf("the missing picture was asked for %d times, want once", got)
	}
}

// A recorded card-sized address is what a card draws, even when the small one
// is in the shape the derivation knows.
func TestARecordedPictureWinsOverADerivedOne(t *testing.T) {
	a := newApp()
	install, profile := fakeGame(t)
	addMod(t, profile, "111", "a.vpk")
	a.modsLayout = modsLayoutGrid
	recorded := "https://images.gamebanana.com/img/ss/mods/530-recorded.jpg"
	a.library = map[string]config.ModInfo{
		"111": {Name: "Yamato Cyber", Thumb: address(1), ThumbLarge: recorded},
	}
	a.thumbnails = newImages()
	stub := &siteStub{body: jpegOf(t, 530, 424)}
	a.thumbnails.client = &http.Client{Transport: stub}
	mods, err := profile.Read()
	if err != nil {
		t.Fatal(err)
	}
	a.install, a.mods = install, mods
	tt := ui.NewTester(a.view, 1280, 800)
	tt.Frame()
	tt.Frame()
	settled(t, a.thumbnails)

	if got := stub.count(recorded); got != 1 {
		t.Errorf("the recorded picture was asked for %d times, want once", got)
	}
	if got := stub.count(largePictureAddress("https://images.gamebanana.com/img/ss/mods/220-90_abc.jpg")); got != 0 {
		t.Errorf("the derived picture was asked for %d times although one was recorded", got)
	}
}
