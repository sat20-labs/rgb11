package strict_encoding

import "io"

// SAT20 Go API adapters. These are names only, not version-specific codec
// paths. The protocol uses StreamReader and StreamWriter directly.
type Decoder = StreamReader
type Encoder = StreamWriter

func NewDecoder(r io.Reader) *Decoder { return NewStreamReader(r) }
func NewEncoder(w io.Writer) *Encoder { return NewStreamWriter(w) }

func (r *StreamReader) Raw(size uint64) ([]byte, error) { return r.ReadRaw(size) }
func (w *StreamWriter) Raw(data []byte) error           { return w.WriteRaw(data) }
