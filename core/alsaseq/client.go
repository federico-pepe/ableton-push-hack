package alsaseq

// client.go — open a /dev/snd/seq fd, create a port, subscribe to a source.
// Replaces the 4-step open/CLIENT_ID/CREATE_PORT/SUBSCRIBE sequence that was
// duplicated in five places: push-manager's midi.go (LED/CC output port,
// "Push Manager In"), automation's midi.go (CC output port, clock input
// port), and keyboard-visualizer's midi.go ("Keyboard Viz In").

import (
	"encoding/binary"
	"fmt"
	"syscall"
	"unsafe"
)

// Addr is an ALSA sequencer client:port address.
type Addr struct {
	Client byte
	Port   byte
}

// Client is an open connection to /dev/snd/seq with one created port.
type Client struct {
	fd   int
	id   byte // our ALSA client ID
	port byte // our created port
}

// Open opens /dev/snd/seq and resolves our client ID. The client has no
// port yet — call CreatePort next.
func Open() (*Client, error) {
	fd, err := syscall.Open(Dev, syscall.O_RDWR|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", Dev, err)
	}

	var clientID int32
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd),
		IoctlClientID, uintptr(unsafe.Pointer(&clientID))); errno != 0 {
		syscall.Close(fd)
		return nil, fmt.Errorf("CLIENT_ID ioctl: %w", errno)
	}

	return &Client{fd: fd, id: byte(clientID)}, nil
}

// CreatePort creates a port named name with the given capability and port
// type bits (see CapRead/CapWrite/CapSubsRead/CapSubsWrite and
// PortTypeMidi/PortTypeApp), and returns the created port number.
func (c *Client) CreatePort(name string, caps, typ uint32) (byte, error) {
	portInfo := make([]byte, PortInfoSize)
	portInfo[PortOffAddrClient] = c.id
	copy(portInfo[PortOffName:], name+"\x00")
	binary.LittleEndian.PutUint32(portInfo[PortOffCapability:], caps)
	binary.LittleEndian.PutUint32(portInfo[PortOffType:], typ)

	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(c.fd),
		IoctlCreatePort, uintptr(unsafe.Pointer(&portInfo[0]))); errno != 0 {
		return 0, fmt.Errorf("CREATE_PORT ioctl: %w", errno)
	}
	c.port = portInfo[PortOffAddrPort]
	return c.port, nil
}

// Subscribe subscribes our port to receive events sent from src.
func (c *Client) Subscribe(src Addr) error {
	sub := make([]byte, SubSize)
	sub[SubOffSenderClient] = src.Client
	sub[SubOffSenderPort] = src.Port
	sub[SubOffDestClient] = c.id
	sub[SubOffDestPort] = c.port

	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(c.fd),
		IoctlSubscribePort, uintptr(unsafe.Pointer(&sub[0]))); errno != 0 {
		return fmt.Errorf("SUBSCRIBE_PORT ioctl: %w", errno)
	}
	return nil
}

// ConnectTo is Subscribe in reverse: it makes our port the SENDER and dst
// the DESTINATION, instead of a source we receive from. A direct write
// (SendNote/SendCC/WriteEvent) reaches some destination ports unsolicited —
// confirmed for Push 3's Live Port, which is why push-manager's LED API
// never needed this — but others reject an unconnected sender with ENODEV;
// confirmed for Push 3's User Port (see docs/push3-internals.md, "User
// Mode"). Call this once before writing to such a port. errors.Is(err,
// syscall.EBUSY) means it's already connected, not a real failure.
func (c *Client) ConnectTo(dst Addr) error {
	sub := make([]byte, SubSize)
	sub[SubOffSenderClient] = c.id
	sub[SubOffSenderPort] = c.port
	sub[SubOffDestClient] = dst.Client
	sub[SubOffDestPort] = dst.Port

	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(c.fd),
		IoctlSubscribePort, uintptr(unsafe.Pointer(&sub[0]))); errno != 0 {
		return fmt.Errorf("SUBSCRIBE_PORT ioctl (connect to %+v): %w", dst, errno)
	}
	return nil
}

// SetName sets the client name shown in /proc/asound/seq/clients and
// aconnect (default "Client-<id>"). Live's port list on Push shows the PORT
// name, so this is for diagnosis, not for the user. Longer names are cut
// at 63 bytes.
func (c *Client) SetName(name string) error {
	info := make([]byte, ClientInfoSize)
	binary.LittleEndian.PutUint32(info[0:], uint32(c.id))
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(c.fd),
		IoctlGetClientInfo, uintptr(unsafe.Pointer(&info[0]))); errno != 0 {
		return fmt.Errorf("GET_CLIENT_INFO ioctl: %w", errno)
	}
	field := info[ClientInfoOffName : ClientInfoOffName+ClientInfoNameLen]
	for i := range field {
		field[i] = 0
	}
	copy(field[:ClientInfoNameLen-1], name)
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(c.fd),
		IoctlSetClientInfo, uintptr(unsafe.Pointer(&info[0]))); errno != 0 {
		return fmt.Errorf("SET_CLIENT_INFO ioctl: %w", errno)
	}
	return nil
}

// Addr returns this client's own client:port address.
func (c *Client) Addr() Addr { return Addr{Client: c.id, Port: c.port} }

// FD returns the underlying file descriptor, e.g. for a blocking Read loop.
func (c *Client) FD() int { return c.fd }

// Close closes the underlying fd.
func (c *Client) Close() error { return syscall.Close(c.fd) }

// Unsubscribe drops a subscription Subscribe made: src stops reaching our
// port. Same struct as subscribe, the UNSUBSCRIBE ioctl. ENOENT when there
// was none.
func (c *Client) Unsubscribe(src Addr) error {
	sub := make([]byte, SubSize)
	sub[SubOffSenderClient] = src.Client
	sub[SubOffSenderPort] = src.Port
	sub[SubOffDestClient] = c.id
	sub[SubOffDestPort] = c.port

	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(c.fd),
		IoctlUnsubscribePort, uintptr(unsafe.Pointer(&sub[0]))); errno != 0 {
		return fmt.Errorf("UNSUBSCRIBE_PORT ioctl: %w", errno)
	}
	return nil
}
