package lock

// Opcodes from wayland.xml and ext-session-lock-v1.xml: requests and events
// are numbered separately, in declaration order.

const (
	displaySync        = 0
	displayGetRegistry = 1

	displayEventError    = 0
	displayEventDeleteID = 1
)

const (
	registryBind = 0

	registryEventGlobal       = 0
	registryEventGlobalRemove = 1
)

const callbackEventDone = 0

const compositorCreateSurface = 0

const shmCreatePool = 0

const (
	shmPoolCreateBuffer = 0
	shmPoolDestroy      = 1

	// shmXRGB8888 is a wl_shm format every compositor must support.
	shmXRGB8888 = 1
)

const (
	bufferDestroy      = 0
	bufferEventRelease = 0
)

const (
	surfaceDestroy        = 0
	surfaceAttach         = 1
	surfaceFrame          = 3
	surfaceCommit         = 6
	surfaceSetBufferScale = 8
	surfaceDamageBuffer   = 9
)

const (
	seatGetKeyboard = 1

	seatEventCapabilities = 0
	seatCapKeyboard       = 2
)

const (
	keyboardRelease = 0

	keyboardEventKeymap     = 0
	keyboardEventLeave      = 2
	keyboardEventKey        = 3
	keyboardEventModifiers  = 4
	keyboardEventRepeatInfo = 5

	keymapFormatXKBV1 = 1
	keyStatePressed   = 1
)

const (
	outputRelease = 0

	outputEventDone  = 2
	outputEventScale = 3
)

const lockManagerLock = 1

const (
	lockGetLockSurface   = 1
	lockUnlockAndDestroy = 2

	lockEventLocked   = 0
	lockEventFinished = 1
)

const (
	lockSurfaceDestroy      = 0
	lockSurfaceAckConfigure = 1

	lockSurfaceEventConfigure = 0
)

// Versions bound: the oldest that has every request and event used here.
const (
	compositorVersion = 4 // damage_buffer
	outputMinVersion  = 2 // scale and done
	outputMaxVersion  = 3 // release
	// seatMaxVersion stays below 10, where keys may arrive as "repeated".
	seatMaxVersion = 7
)
