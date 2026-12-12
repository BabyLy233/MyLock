package app

import (
	"bytes"
	"io"
	"net/http"
	"sync"
	"testing"

	"github.com/egoist/mygo/ui"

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
