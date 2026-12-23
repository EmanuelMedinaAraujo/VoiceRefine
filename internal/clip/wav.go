package clip

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"time"
)

// The recorder writes raw 16-bit mono samples at 16 kHz, the format Voxtype itself feeds its models.
const (
	SampleRate     = 16000
	bytesPerSample = 2
)

// RawDuration is how much audio n bytes of raw samples hold.
func RawDuration(n int64) time.Duration {
	return time.Duration(n/bytesPerSample) * time.Second / SampleRate
}

func rawBytes(d time.Duration) int64 {
	return int64(d * SampleRate / time.Second * bytesPerSample)
}

// RawToWAV wraps the raw recording in a WAV header. When limit is positive, the audio after it is
// left out. It returns the length of the written audio.
func RawToWAV(rawPath, wavPath string, limit time.Duration) (time.Duration, error) {
	raw, err := os.Open(rawPath)
	if err != nil {
		return 0, err
	}
	defer raw.Close()
	st, err := raw.Stat()
	if err != nil {
		return 0, err
	}
	n := st.Size() - st.Size()%bytesPerSample
	if limit > 0 {
		n = min(n, rawBytes(limit))
	}

	tmp := wavPath + ".tmp"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return 0, err
	}
	defer os.Remove(tmp)
	if err := writeHeader(out, n); err != nil {
		out.Close()
		return 0, err
	}
	if _, err := io.CopyN(out, raw, n); err != nil {
		out.Close()
		return 0, err
	}
	if err := out.Close(); err != nil {
		return 0, err
	}
	return RawDuration(n), os.Rename(tmp, wavPath)
}

// EncodeWAV wraps raw samples held in memory in a WAV header, the same file RawToWAV writes.
func EncodeWAV(pcm []byte) []byte {
	pcm = pcm[:len(pcm)-len(pcm)%bytesPerSample]
	var b bytes.Buffer
	writeHeader(&b, int64(len(pcm)))
	b.Write(pcm)
	return b.Bytes()
}

func writeHeader(w io.Writer, dataBytes int64) error {
	h := struct {
		Riff          [4]byte
		Size          uint32
		Wave          [4]byte
		Fmt           [4]byte
		FmtSize       uint32
		Format        uint16
		Channels      uint16
		Rate          uint32
		ByteRate      uint32
		BlockAlign    uint16
		BitsPerSample uint16
		Data          [4]byte
		DataSize      uint32
	}{
		[4]byte{'R', 'I', 'F', 'F'}, uint32(36 + dataBytes), [4]byte{'W', 'A', 'V', 'E'},
		[4]byte{'f', 'm', 't', ' '}, 16, 1, 1, SampleRate, SampleRate * bytesPerSample, bytesPerSample, 16,
		[4]byte{'d', 'a', 't', 'a'}, uint32(dataBytes),
	}
	return binary.Write(w, binary.LittleEndian, h)
}

// DecodeWAV returns the raw samples of a WAV file that is already in the format the clips use.
func DecodeWAV(wav []byte) ([]byte, error) {
	if len(wav) < 12 || string(wav[:4]) != "RIFF" || string(wav[8:12]) != "WAVE" {
		return nil, errors.New("not a WAV file")
	}
	known := false
	for rest := wav[12:]; len(rest) >= 8; {
		id, size := string(rest[:4]), int(binary.LittleEndian.Uint32(rest[4:8]))
		body := rest[8:]
		switch id {
		case "fmt ":
			if size < 16 || len(body) < 16 {
				return nil, errors.New("broken WAV header")
			}
			format, channels := binary.LittleEndian.Uint16(body), binary.LittleEndian.Uint16(body[2:])
			rate, bits := binary.LittleEndian.Uint32(body[4:]), binary.LittleEndian.Uint16(body[14:])
			if format != 1 || channels != 1 || rate != SampleRate || bits != 8*bytesPerSample {
				return nil, fmt.Errorf("need 16-bit mono at %d Hz, got format %d, %d channel(s), %d Hz, %d bits", SampleRate, format, channels, rate, bits)
			}
			known = true
		case "data":
			if !known {
				return nil, errors.New("WAV data without a format")
			}
			pcm := body[:min(size, len(body))]
			pcm = pcm[:len(pcm)-len(pcm)%bytesPerSample]
			if len(pcm) == 0 {
				return nil, errors.New("WAV file without audio")
			}
			return pcm, nil
		}
		skip := size + size%2 // chunks are padded to an even length
		if skip > len(body) {
			break
		}
		rest = body[skip:]
	}
	return nil, errors.New("WAV file without audio")
}
