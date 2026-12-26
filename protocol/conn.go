// Package protocol — conn.go
package protocol

import (
	"fmt"
	"net"
	"sync"

	"google.golang.org/protobuf/proto"
)

// Conn is one plug-in connection, used by one goroutine.
type Conn struct {
	nc     net.Conn
	once   sync.Once
	closed chan struct{}
}

// NewConn wraps a connection whose Hello has been answered.
func NewConn(nc net.Conn) *Conn { return &Conn{nc: nc, closed: make(chan struct{})} }

// ReadRequest reads the next request frame.
func (c *Conn) ReadRequest() (Op, []byte, error) { return ReadFrame(c.nc) }

// Reply sends the reply of a request op.
func (c *Conn) Reply(op Op, msg proto.Message) error { return Encode(c.nc, op.Reply(), msg) }

// Frame sends a frame built by the caller, header included.
func (c *Conn) Frame(frame []byte) error {
	_, err := c.nc.Write(frame)
	return err
}

// Raw sends a frame with an arbitrary body (tests that send malformed frames).
func (c *Conn) Raw(op Op, body []byte) error { return WriteFrame(c.nc, op, body) }

// Fail sends an error reply.
func (c *Conn) Fail(e *Error) error { return Encode(c.nc, OpError, e) }

// Waiting sends a lock wait notice naming the holder's connection id.
func (c *Conn) Waiting(holder uint64) error { return Encode(c.nc, OpWaiting, &Waiting{Holder: holder}) }

// AskImages sends an ImagesNeeded frame and reads the client's ImagesReply (D-86).
func (c *Conn) AskImages(req *ImagesNeeded) (*ImagesReply, error) {
	if err := Encode(c.nc, OpImagesNeeded, req); err != nil {
		return nil, err
	}
	op, body, err := ReadFrame(c.nc)
	if err != nil {
		return nil, err
	}
	if op != OpImagesNeeded {
		return nil, fmt.Errorf("protocol: expected ImagesNeeded reply, got %s", op)
	}
	var r ImagesReply
	if err := Decode(body, &r); err != nil {
		return nil, err
	}
	return &r, nil
}

// Close closes the connection.
func (c *Conn) Close() {
	c.once.Do(func() {
		close(c.closed)
		c.nc.Close()
	})
}

// Done is closed when the connection closes.
func (c *Conn) Done() <-chan struct{} { return c.closed }
