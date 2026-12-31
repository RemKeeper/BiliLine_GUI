package audio

import (
	"bufio"
	"encoding/binary"
	"errors"
	"io"

	"github.com/Eyevinn/mp4ff/bits"
	"github.com/Eyevinn/mp4ff/mp4"
	"github.com/gen2brain/aac"
)

var errNativeAAC = errors.New("audio: native AAC decoder cannot play this stream")

// nativeAAC demuxes fragmented MP4 and decodes AAC access units to 48 kHz stereo s16le.
type nativeAAC struct {
	src     *bufio.Reader
	dec     *aac.Decoder
	moov    *mp4.MoovBox
	trex    *mp4.TrexBox
	trackID uint32
	frag    *mp4.FragmentDecoder
	pos     uint64
	fragBuf []byte
	pcm     []byte
	float   []float32
	rate    int
	eof     bool
	err     error
}

func decodeBilibiliNative(src io.Reader) (io.Reader, error) {
	d, err := openNativeAAC(src)
	if err != nil {
		return nil, err
	}
	if err := d.fill(); err != nil && len(d.pcm) == 0 {
		return nil, err
	}
	if len(d.pcm) == 0 {
		return nil, errNativeAAC
	}
	var pcm io.Reader = d
	if d.rate != sampleRate {
		pcm = &resampler{src: bufio.NewReader(d), rate: d.rate}
	}
	return &safePCM{src: pcm}, nil
}

func openNativeAAC(src io.Reader) (*nativeAAC, error) {
	br := bufio.NewReaderSize(src, 64<<10)
	var moov *mp4.MoovBox
	var pos uint64
	for {
		box, err := mp4.DecodeBox(pos, br)
		if err != nil {
			return nil, err
		}
		pos += box.Size()
		if box.Type() == "moov" {
			moov = box.(*mp4.MoovBox)
		}
		next, err := peekBoxType(br)
		if err != nil {
			return nil, err
		}
		if moov != nil && (next == "moof" || next == "styp" || next == "sidx" || next == "emsg" || next == "prft") {
			break
		}
	}
	trackID, asc, err := aacTrack(moov)
	if err != nil {
		return nil, err
	}
	cfg, err := aac.ParseConfig(asc)
	if err != nil {
		return nil, err
	}
	dec, err := aac.NewDecoder(cfg)
	if err != nil {
		return nil, err
	}
	rate := cfg.SampleRate
	if cfg.SBR && cfg.ExtSampleRate > 0 {
		rate = cfg.ExtSampleRate
	}
	if rate <= 0 {
		return nil, errNativeAAC
	}
	var trex *mp4.TrexBox
	if moov.Mvex != nil {
		trex, _ = moov.Mvex.GetTrex(trackID)
	}
	return &nativeAAC{
		src:     br,
		dec:     dec,
		moov:    moov,
		trex:    trex,
		trackID: trackID,
		frag:    &mp4.FragmentDecoder{Moov: moov},
		pos:     pos,
		rate:    rate,
	}, nil
}

func peekBoxType(br *bufio.Reader) (string, error) {
	h, err := br.Peek(8)
	if err != nil {
		return "", err
	}
	return string(h[4:8]), nil
}

func fragmentBoxAhead(br *bufio.Reader) bool {
	next, err := peekBoxType(br)
	if err != nil {
		return false
	}
	switch next {
	case "moof", "styp", "sidx", "emsg", "prft", "free", "skip":
		return true
	}
	return false
}

func aacTrack(moov *mp4.MoovBox) (uint32, []byte, error) {
	if moov == nil {
		return 0, nil, errNativeAAC
	}
	for _, trak := range moov.Traks {
		if trak == nil || trak.Tkhd == nil || trak.Mdia == nil || trak.Mdia.Minf == nil || trak.Mdia.Minf.Stbl == nil || trak.Mdia.Minf.Stbl.Stsd == nil {
			continue
		}
		if trak.Mdia.Hdlr != nil && trak.Mdia.Hdlr.HandlerType != "soun" {
			continue
		}
		mp4a := trak.Mdia.Minf.Stbl.Stsd.Mp4a
		if mp4a == nil || mp4a.Esds == nil || mp4a.Esds.DecConfigDescriptor == nil || mp4a.Esds.DecConfigDescriptor.DecSpecificInfo == nil {
			continue
		}
		asc := mp4a.Esds.DecConfigDescriptor.DecSpecificInfo.DecConfig
		if len(asc) == 0 {
			continue
		}
		return trak.Tkhd.TrackID, asc, nil
	}
	return 0, nil, errNativeAAC
}

func (d *nativeAAC) Read(b []byte) (int, error) {
	for len(d.pcm) == 0 && d.err == nil {
		if err := d.fill(); err != nil {
			d.err = err
		}
	}
	if len(d.pcm) == 0 {
		if d.err != nil {
			return 0, d.err
		}
		return 0, io.EOF
	}
	n := copy(b, d.pcm)
	d.pcm = d.pcm[n:]
	return n, nil
}

func (d *nativeAAC) fill() error {
	for len(d.pcm) == 0 {
		if d.eof {
			return io.EOF
		}
		if !fragmentBoxAhead(d.src) {
			d.eof = true
			return io.EOF
		}
		var err error
		d.fragBuf, err = mp4.ReadFragmentBytes(d.src, d.fragBuf[:0])
		if err != nil {
			d.eof = true
			if errors.Is(err, io.EOF) {
				return io.EOF
			}
			return err
		}
		frag, err := d.frag.DecodeSR(bits.NewFixedSliceReader(d.fragBuf), d.pos)
		d.pos += uint64(len(d.fragBuf))
		if err != nil {
			return err
		}
		samples, err := frag.GetFullSamples(d.trex)
		if err != nil {
			return err
		}
		for _, sample := range samples {
			if len(sample.Data) == 0 {
				continue
			}
			d.float, err = d.dec.Decode(d.float[:0], sample.Data)
			if err != nil {
				return err
			}
			d.appendPCM(d.float)
			cfg := d.dec.Config()
			rate := cfg.SampleRate
			if (cfg.SBR || cfg.PS) && cfg.ExtSampleRate > 0 {
				rate = cfg.ExtSampleRate
			}
			if rate > 0 {
				d.rate = rate
			}
		}
	}
	return nil
}

func (d *nativeAAC) appendPCM(samples []float32) {
	cfg := d.dec.Config()
	ch := cfg.Channels
	if ch <= 0 {
		ch = 2
	}
	frames := len(samples) / ch
	need := frames * 4
	start := len(d.pcm)
	d.pcm = append(d.pcm, make([]byte, need)...)
	out := d.pcm[start:]
	for i := 0; i < frames; i++ {
		var left, right float32
		switch {
		case ch == 1:
			left = samples[i]
			right = left
		default:
			left = samples[i*ch]
			right = samples[i*ch+1]
		}
		binary.LittleEndian.PutUint16(out[i*4:], uint16(floatToS16(left)))
		binary.LittleEndian.PutUint16(out[i*4+2:], uint16(floatToS16(right)))
	}
}

func floatToS16(v float32) int16 {
	if v > 1 {
		v = 1
	} else if v < -1 {
		v = -1
	}
	return int16(v * 32767)
}
