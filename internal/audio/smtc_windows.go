//go:build windows && (amd64 || arm64)

package audio

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"unicode/utf16"
	"unsafe"

	"github.com/rs/zerolog/log"
	"golang.org/x/sys/windows"
)

// Windows shows what plays (the media overlay, the lock screen) and sends
// media keys through SystemMediaTransportControls, got for a hidden window
// as Chromium's are, on a thread of their own (docs/daemon.md#threading).

var (
	combase = windows.NewLazySystemDLL("combase.dll")
	shell32 = windows.NewLazySystemDLL("shell32.dll")
	user32  = windows.NewLazySystemDLL("user32.dll")

	roInitialize           = combase.NewProc("RoInitialize")
	roUninitialize         = combase.NewProc("RoUninitialize")
	roGetActivationFactory = combase.NewProc("RoGetActivationFactory")
	roActivateInstance     = combase.NewProc("RoActivateInstance")
	windowsCreateString    = combase.NewProc("WindowsCreateString")
	windowsDeleteString    = combase.NewProc("WindowsDeleteString")

	setCurrentProcessExplicitAppUserModelID = shell32.NewProc("SetCurrentProcessExplicitAppUserModelID")

	registerClassExW = user32.NewProc("RegisterClassExW")
	createWindowExW  = user32.NewProc("CreateWindowExW")
	destroyWindow    = user32.NewProc("DestroyWindow")
	defWindowProcW   = user32.NewProc("DefWindowProcW")
	getMessageW      = user32.NewProc("GetMessageW")
	dispatchMessageW = user32.NewProc("DispatchMessageW")
	postMessageW     = user32.NewProc("PostMessageW")
)

type guid struct {
	data1        uint32
	data2, data3 uint16
	data4        [8]byte
}

// Interface IDs, from the Windows SDK's headers.
var (
	iidIUnknown     = guid{0x00000000, 0x0000, 0x0000, [8]byte{0xc0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}}
	iidIAgileObject = guid{0x94ea2b94, 0xe9cc, 0x49e0, [8]byte{0xc0, 0xff, 0xee, 0x64, 0xca, 0x8f, 0x5b, 0x90}}
	// TypedEventHandler<SystemMediaTransportControls, …ButtonPressedEventArgs>
	// and <…, PlaybackPositionChangeRequestedEventArgs>.
	iidButtonPressedHandler   = guid{0x0557e996, 0x7b23, 0x5bae, [8]byte{0xaa, 0x81, 0xea, 0x0d, 0x67, 0x11, 0x43, 0xa4}}
	iidPositionRequestHandler = guid{0x44e34f15, 0xbdc0, 0x50a7, [8]byte{0xac, 0xe4, 0x39, 0xe9, 0x1f, 0xb7, 0x53, 0xf1}}

	iidSMTCInterop      = guid{0xddb0472d, 0xc911, 0x4a1f, [8]byte{0x86, 0xd9, 0xdc, 0x3d, 0x71, 0xa9, 0x5f, 0x5a}}
	iidSMTC             = guid{0x99fa3ff4, 0x1742, 0x42a6, [8]byte{0x90, 0x2e, 0x08, 0x7d, 0x41, 0xf9, 0x65, 0xec}}
	iidSMTC2            = guid{0xea98d2f6, 0x7f3c, 0x4af2, [8]byte{0xa5, 0x86, 0x72, 0x88, 0x98, 0x08, 0xef, 0xb1}}
	iidMusicProperties2 = guid{0x00368462, 0x97d3, 0x44b9, [8]byte{0xb0, 0x0f, 0x00, 0x8a, 0xfc, 0xef, 0xaf, 0x18}}
	iidTimeline         = guid{0x5125316a, 0xc3a2, 0x475b, [8]byte{0x85, 0x07, 0x93, 0x53, 0x4d, 0xc8, 0x8f, 0x15}}
	iidStreamRefStatics = guid{0x857309dc, 0x3fbf, 0x4e7d, [8]byte{0x98, 0x6f, 0xef, 0x3b, 0x1a, 0x07, 0xa9, 0x64}}
	iidURIFactory       = guid{0x44a9796f, 0x723e, 0x4fdf, [8]byte{0xa2, 0x18, 0x03, 0x3e, 0x75, 0xb0, 0xc0, 0x84}}
)

// Methods' vtable indices (windows.media.h); IInspectable's are 0 to 5.
const (
	interopGetForWindow = 6

	smtcPutPlaybackStatus    = 7
	smtcGetDisplayUpdater    = 8
	smtcPutIsEnabled         = 11
	smtcPutIsPlayEnabled     = 13
	smtcPutIsStopEnabled     = 15
	smtcPutIsPauseEnabled    = 17
	smtcPutIsPreviousEnabled = 25
	smtcPutIsNextEnabled     = 27
	smtcAddButtonPressed     = 32
	smtcRemoveButtonPressed  = 33

	smtc2UpdateTimeline          = 12
	smtc2AddPositionRequested    = 13
	smtc2RemovePositionRequested = 14

	updaterPutType            = 7
	updaterPutThumbnail       = 11
	updaterGetMusicProperties = 12
	updaterClearAll           = 16
	updaterUpdate             = 17

	musicPutTitle       = 7
	musicPutArtist      = 11
	music2PutAlbumTitle = 7

	timelinePutEndTime     = 9
	timelinePutMaxSeekTime = 13
	timelinePutPosition    = 15

	buttonArgsGetButton           = 6
	positionArgsGetRequestedTime  = 6
	uriFactoryCreateURI           = 6
	streamRefStaticsCreateFromURI = 7
)

const (
	sOK                = 0
	eNoInterface       = 0x80004002
	roInitSingleThread = 0
	mediaTypeMusic     = 1
	wmApp              = 0x8000
	wsPopup            = 0x80000000
)

// smtcControls make every call on their thread, which publish and close
// wake through the window's queue.
type smtcControls struct {
	command func(Event)
	start   sync.Once

	// mu guards hwnd through isClosed.
	mu sync.Mutex
	// hwnd is set once the controls work.
	hwnd uintptr
	// np waits for the thread while isDirty.
	np                nowPlaying
	isDirty, isClosed bool

	// The thread's alone.
	controls, controls2    uintptr
	buttonToken, seekToken uintptr // EventRegistrationTokens
	shown                  Info
	buttons, seeks         smtcHandler
}

func newControls(command func(Event)) controls { return &smtcControls{command: command} }

// claim makes the controls, with the first song.
func (c *smtcControls) claim() { c.start.Do(func() { go c.run() }) }

func (c *smtcControls) publish(np nowPlaying) {
	c.mu.Lock()
	c.np, c.isDirty = np, true
	hwnd := c.hwnd
	c.mu.Unlock()
	wake(hwnd)
}

func (c *smtcControls) close() {
	c.mu.Lock()
	c.isClosed = true
	hwnd := c.hwnd
	c.mu.Unlock()
	wake(hwnd)
}

func wake(hwnd uintptr) {
	if hwnd != 0 {
		_, _, _ = postMessageW.Call(hwnd, wmApp, 0, 0)
	}
}

// run is the controls' thread, in a single-threaded apartment whose
// messages it serves; the thread ends with it.
func (c *smtcControls) run() {
	runtime.LockOSThread()
	if err := actAsDesktop(); err != nil {
		log.Debug().Err(err).Msg("media controls not named as the app")
	}
	if hr, _, _ := roInitialize.Call(roInitSingleThread); failed(hr) {
		log.Debug().Err(hresult("RoInitialize", hr)).Msg("no media controls")
		return
	}
	defer func() { _, _, _ = roUninitialize.Call() }()
	hwnd, err := newHiddenWindow()
	if err != nil {
		log.Debug().Err(err).Msg("no window for the media controls")
		return
	}
	defer func() { _, _, _ = destroyWindow.Call(hwnd) }()
	if err := c.open(hwnd); err != nil {
		log.Debug().Err(err).Msg("no media controls")
		c.shut()
		return
	}
	c.mu.Lock()
	c.hwnd = hwnd
	c.mu.Unlock()
	for c.drain() {
		if !waitWake(hwnd) {
			break
		}
	}
	c.shut()
}

// desktopExe is the Desktop beside ytmd.
const desktopExe = "YT Music Player.exe"

// actAsDesktop gives ytmd the AppUserModelID Windows gives the installer's
// Start menu entry, the Desktop's path, so that the media overlay shows
// the app's name and icon (docs/release.md#the-helpers).
func actAsDesktop() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	id, err := windows.UTF16PtrFromString(filepath.Join(filepath.Dir(exe), desktopExe))
	if err != nil {
		return err
	}
	if hr, _, _ := setCurrentProcessExplicitAppUserModelID.Call(uintptr(unsafe.Pointer(id))); failed(hr) {
		return hresult("SetCurrentProcessExplicitAppUserModelID", hr)
	}
	return nil
}

// waitWake serves the thread's messages, the system's for the window or
// COM, until publish or close posts wmApp; false if the queue fails.
func waitWake(hwnd uintptr) bool {
	var m msg
	for {
		// 0 is WM_QUIT, -1 an error.
		if r, _, _ := getMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0); r == 0 || r&(1<<31) != 0 {
			return false
		}
		if m.hwnd == hwnd && m.message == wmApp {
			return true
		}
		_, _, _ = dispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}

// drain applies what publish and close left; false once closed.
func (c *smtcControls) drain() bool {
	c.mu.Lock()
	np, isDirty, isClosed := c.np, c.isDirty, c.isClosed
	c.isDirty = false
	c.mu.Unlock()
	if isDirty {
		c.apply(np)
	}
	return !isClosed
}

// open gets the window's controls and their events.
func (c *smtcControls) open(hwnd uintptr) error {
	interop, err := activationFactory("Windows.Media.SystemMediaTransportControls", &iidSMTCInterop)
	if err != nil {
		return err
	}
	defer release(interop)
	hr := comCall(
		interop,
		interopGetForWindow,
		hwnd,
		uintptr(unsafe.Pointer(&iidSMTC)),
		uintptr(unsafe.Pointer(&c.controls)),
	)
	if failed(hr) {
		return hresult("GetForWindow", hr)
	}
	c.buttons = newSMTCHandler(func(args uintptr) {
		var button int32
		if failed(comCall(args, buttonArgsGetButton, uintptr(unsafe.Pointer(&button)))) {
			return
		}
		if ev, ok := smtcButtonEvent(button); ok {
			c.command(ev)
		}
	})
	hr = comCall(c.controls, smtcAddButtonPressed, c.buttons.object(), uintptr(unsafe.Pointer(&c.buttonToken)))
	if failed(hr) {
		return hresult("add_ButtonPressed", hr)
	}
	for _, put := range []int{
		smtcPutIsPlayEnabled, smtcPutIsPauseEnabled, smtcPutIsStopEnabled,
		smtcPutIsNextEnabled, smtcPutIsPreviousEnabled, smtcPutIsEnabled,
	} {
		comCall(c.controls, put, 1)
	}
	// Seeking needs the second interface (Windows 10 1607).
	if c.controls2 = queryInterface(c.controls, &iidSMTC2); c.controls2 != 0 {
		c.seeks = newSMTCHandler(func(args uintptr) {
			var at int64
			if !failed(comCall(args, positionArgsGetRequestedTime, uintptr(unsafe.Pointer(&at)))) {
				c.command(smtcSeekEvent(at))
			}
		})
		comCall(c.controls2, smtc2AddPositionRequested, c.seeks.object(), uintptr(unsafe.Pointer(&c.seekToken)))
	}
	return nil
}

// shut lets the media keys go.
func (c *smtcControls) shut() {
	c.mu.Lock()
	c.hwnd = 0
	c.mu.Unlock()
	if c.controls == 0 {
		return
	}
	comCall(c.controls, smtcPutIsEnabled, 0)
	comCall(c.controls, smtcRemoveButtonPressed, c.buttonToken)
	if c.controls2 != 0 {
		comCall(c.controls2, smtc2RemovePositionRequested, c.seekToken)
		release(c.controls2)
	}
	release(c.controls)
	c.controls, c.controls2 = 0, 0
}

func (c *smtcControls) apply(np nowPlaying) {
	t := newSMTCTimeline(np)
	if np.state == stateStopped {
		np.Info = Info{}
	}
	if np.Info != c.shown {
		c.display(np.Info)
		c.shown = np.Info
	}
	comCall(c.controls, smtcPutPlaybackStatus, uintptr(t.status))
	if c.controls2 != 0 && t.status != smtcClosed {
		c.updateTimeline(t)
	}
}

// display shows info, none when zero.
func (c *smtcControls) display(info Info) {
	var updater uintptr
	if failed(comCall(c.controls, smtcGetDisplayUpdater, uintptr(unsafe.Pointer(&updater)))) {
		return
	}
	defer release(updater)
	comCall(updater, updaterClearAll)
	if info != (Info{}) {
		comCall(updater, updaterPutType, mediaTypeMusic)
		var music uintptr
		if !failed(comCall(updater, updaterGetMusicProperties, uintptr(unsafe.Pointer(&music)))) {
			withHString(info.Title, func(h uintptr) { comCall(music, musicPutTitle, h) })
			withHString(info.Artist, func(h uintptr) { comCall(music, musicPutArtist, h) })
			if music2 := queryInterface(music, &iidMusicProperties2); music2 != 0 {
				withHString(info.Album, func(h uintptr) { comCall(music2, music2PutAlbumTitle, h) })
				release(music2)
			}
			release(music)
		}
		if art := streamReference(info.ArtURL); art != 0 {
			comCall(updater, updaterPutThumbnail, art)
			release(art)
		}
	}
	comCall(updater, updaterUpdate)
}

func (c *smtcControls) updateTimeline(t smtcTimeline) {
	props, err := activateInstance("Windows.Media.SystemMediaTransportControlsTimelineProperties")
	if err != nil {
		return
	}
	defer release(props)
	timeline := queryInterface(props, &iidTimeline)
	if timeline == 0 {
		return
	}
	defer release(timeline)
	comCall(timeline, timelinePutEndTime, t.end)
	comCall(timeline, timelinePutMaxSeekTime, t.maxSeek)
	comCall(timeline, timelinePutPosition, t.position)
	comCall(c.controls2, smtc2UpdateTimeline, timeline)
}

// streamReference is a RandomAccessStreamReference of url, which the
// system fetches; 0 without one.
func streamReference(url string) uintptr {
	if url == "" {
		return 0
	}
	factory, err := activationFactory("Windows.Foundation.Uri", &iidURIFactory)
	if err != nil {
		return 0
	}
	defer release(factory)
	var uri uintptr
	withHString(url, func(h uintptr) { comCall(factory, uriFactoryCreateURI, h, uintptr(unsafe.Pointer(&uri))) })
	if uri == 0 {
		return 0
	}
	defer release(uri)
	statics, err := activationFactory("Windows.Storage.Streams.RandomAccessStreamReference", &iidStreamRefStatics)
	if err != nil {
		return 0
	}
	defer release(statics)
	var ref uintptr
	comCall(statics, streamRefStaticsCreateFromURI, uri, uintptr(unsafe.Pointer(&ref)))
	return ref
}

// smtcHandler is a COM object of the controls' two event delegates, which
// they call on threads of their own: it is agile. It lives as long as its
// smtcControls, so its reference count is not kept.
type smtcHandler struct {
	vtbl   *[4]uintptr
	invoke func(args uintptr)
}

func newSMTCHandler(invoke func(args uintptr)) smtcHandler {
	return smtcHandler{vtbl: smtcHandlerVtbl(), invoke: invoke}
}

func (h *smtcHandler) object() uintptr { return uintptr(unsafe.Pointer(h)) }

// smtcHandlerVtbl is made once: callbacks are never freed.
var smtcHandlerVtbl = sync.OnceValue(func() *[4]uintptr {
	return &[4]uintptr{
		syscall.NewCallback(func(this, iid, out uintptr) uintptr {
			switch *(*guid)(native(iid)) {
			case iidIUnknown, iidIAgileObject, iidButtonPressedHandler, iidPositionRequestHandler:
				*(*uintptr)(native(out)) = this
				return sOK
			}
			*(*uintptr)(native(out)) = 0
			return eNoInterface
		}),
		syscall.NewCallback(func(uintptr) uintptr { return 1 }),
		syscall.NewCallback(func(uintptr) uintptr { return 1 }),
		syscall.NewCallback(func(this, _, args uintptr) uintptr {
			(*smtcHandler)(native(this)).invoke(args)
			return sOK
		}),
	}
})

// native is the pointer at a native address.
func native(addr uintptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&addr)) }

// comCall calls method i of the COM interface obj. Pointers converted to
// uintptr in the call stay valid until it returns (go:uintptrescapes).
//
//go:uintptrescapes
func comCall(obj uintptr, i int, args ...uintptr) uintptr {
	vtbl := *(*uintptr)(native(obj))
	fn := *(*uintptr)(unsafe.Add(native(vtbl), i*int(unsafe.Sizeof(uintptr(0)))))
	r, _, _ := syscall.SyscallN(fn, append([]uintptr{obj}, args...)...)
	return r
}

// failed reports an HRESULT's severity bit.
func failed(hr uintptr) bool { return hr&(1<<31) != 0 }

func hresult(what string, hr uintptr) error {
	return fmt.Errorf("audio: %s failed (HRESULT %#08x)", what, hr)
}

func release(obj uintptr) {
	if obj != 0 {
		comCall(obj, 2)
	}
}

// queryInterface returns obj's iid, or 0.
func queryInterface(obj uintptr, iid *guid) uintptr {
	var out uintptr
	if failed(comCall(obj, 0, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&out)))) {
		return 0
	}
	return out
}

// withHString passes call an HSTRING of s, deleted after.
func withHString(s string, call func(h uintptr)) {
	u := utf16.Encode([]rune(s))
	var h uintptr
	if len(u) > 0 {
		_, _, _ = windowsCreateString.Call(
			uintptr(unsafe.Pointer(&u[0])),
			uintptr(len(u)),
			uintptr(unsafe.Pointer(&h)),
		)
		defer func() { _, _, _ = windowsDeleteString.Call(h) }()
	}
	call(h)
}

func activationFactory(class string, iid *guid) (uintptr, error) {
	var f uintptr
	var hr uintptr
	withHString(class, func(h uintptr) {
		hr, _, _ = roGetActivationFactory.Call(h, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&f)))
	})
	if failed(hr) {
		return 0, hresult("RoGetActivationFactory "+class, hr)
	}
	return f, nil
}

// activateInstance returns a new instance of class, as IInspectable.
func activateInstance(class string) (uintptr, error) {
	var obj uintptr
	var hr uintptr
	withHString(class, func(h uintptr) {
		hr, _, _ = roActivateInstance.Call(h, uintptr(unsafe.Pointer(&obj)))
	})
	if failed(hr) {
		return 0, hresult("RoActivateInstance "+class, hr)
	}
	return obj, nil
}

// wndClassEx is WNDCLASSEXW.
type wndClassEx struct {
	size, style                        uint32
	wndProc                            uintptr
	clsExtra, wndExtra                 int32
	instance, icon, cursor, background uintptr
	menuName, className                *uint16
	iconSm                             uintptr
}

// msg is MSG.
type msg struct {
	hwnd           uintptr
	message        uint32
	wParam, lParam uintptr
	time           uint32
	pt             struct{ x, y int32 }
	private        uint32
}

// newHiddenWindow makes a top-level window never shown, of a class whose
// procedure is DefWindowProcW: it only names the app to the controls.
func newHiddenWindow() (uintptr, error) {
	class, err := windows.UTF16PtrFromString("YTMusicPlayerMediaControls")
	if err != nil {
		return 0, err
	}
	var instance windows.Handle
	if err := windows.GetModuleHandleEx(0, nil, &instance); err != nil {
		return 0, err
	}
	wc := wndClassEx{wndProc: defWindowProcW.Addr(), instance: uintptr(instance), className: class}
	wc.size = uint32(unsafe.Sizeof(wc))
	if atom, _, err := registerClassExW.Call(uintptr(unsafe.Pointer(&wc))); atom == 0 {
		return 0, err
	}
	hwnd, _, err := createWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(class)),
		0, // no title
		wsPopup,
		0, 0, 0, 0,
		0, // no parent: message-only windows are not known to work
		0,
		uintptr(instance),
		0,
	)
	if hwnd == 0 {
		return 0, err
	}
	return hwnd, nil
}
