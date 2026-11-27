package transport

type Report struct {
	ID   uint32
	Data []byte
	Err  error
}

type ITransport interface {
	FrameSize() int
	Send(frame []byte) error
	Reports() <-chan Report
	Close()
}
