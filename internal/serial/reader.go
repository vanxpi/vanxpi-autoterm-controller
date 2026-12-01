package serial

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/vanxpi/vanxpi-autoterm-controller/internal/command"
	fr "github.com/vanxpi/vanxpi-autoterm-controller/internal/frame"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/logging"
)

func (s *SerialController) readResponse(ctx context.Context, idleTimeout time.Duration, expectedMsgType byte, matchExpected bool) ([]*fr.Frame, error) {
	const bufSize = 1024
	buffer := bytes.NewBuffer(make([]byte, 0, bufSize))
	tmp := make([]byte, bufSize)

	idleTimer := time.NewTimer(idleTimeout)
	defer idleTimer.Stop()

	for {
		if err := ctx.Err(); err != nil {
			if buffer.Len() > 0 {
				if frs, _ := fr.FramesFromBuffer(buffer.Bytes()); len(frs) > 0 {
					return frs, nil
				}
			}
			return nil, err
		}

		n, err := s.port.Read(tmp)
		if err != nil {
			if errors.Is(err, io.EOF) && buffer.Len() > 0 {
				if frs, _ := fr.FramesFromBuffer(buffer.Bytes()); len(frs) > 0 {
					return frs, nil
				}
			}
			return nil, fmt.Errorf("read from serial port: %w", err)
		}

		if n > 0 {
			buffer.Write(tmp[:n])
			if s.verbose {
				origin := ""
				if h := logging.OriginFromContext(ctx); h != "" {
					origin = h
				}
				lg := logging.C("serial")
				if origin != "" {
					lg = lg.With("handler", origin)
				}
				lg.Debugw("serial_in", "payload", hex.EncodeToString(tmp[:n]))
			}
			if !idleTimer.Stop() {
				select {
				case <-idleTimer.C:
				default:
				}
			}
			idleTimer.Reset(idleTimeout)
			continue
		}

		select {
		case <-idleTimer.C:
			if buffer.Len() == 0 {
				return nil, fmt.Errorf("no response received before timeout (%s)", idleTimeout)
			}
			data := buffer.Bytes()
			var framesOut []*fr.Frame
			for {
				start, total, _, _, ok := findFrame(data)
				if !ok {
					break
				}

				frameBytes := append([]byte(nil), data[start:start+total]...)

				// If the caller is waiting for a particular message type
				// (matchExpected), forward any non-matching frames to the
				// frameHandler and return the first matching frame to the
				// caller. This preserves legacy behavior where unsolicited
				// frames seen during an Execute() are forwarded, not
				// delivered as the response.
				if matchExpected {
					if frObj, ferr := fr.FrameFromRaw(frameBytes); ferr == nil && frObj != nil {
						// If this frame doesn't match the expected type and a
						// centralized frame handler exists, treat it as
						// unsolicited and forward it. Otherwise, return it
						// to the caller as the response.
						if !(frObj.Sender != command.SenderDiagnostic && frObj.MsgType == expectedMsgType) {
							if s.frameHandler != nil {
								frObj.FromExecute = false
								go s.frameHandler(frObj)
								data = append(data[:start], data[start+total:]...)
								buffer.Reset()
								if len(data) > 0 {
									buffer.Write(data)
								}
								idleTimer.Reset(idleTimeout)
								continue
							}
							// No frameHandler: return this frame as response
							frObj.FromExecute = true
							return []*fr.Frame{frObj}, nil
						}
						// It's an expected response — return it to caller.
						frObj.FromExecute = true
						return []*fr.Frame{frObj}, nil
					}
					// Could not parse frame; remove and continue scanning.
					data = append(data[:start], data[start+total:]...)
					buffer.Reset()
					if len(data) > 0 {
						buffer.Write(data)
					}
					continue
				}

				// If we are not matching a specific expected type, then
				// legacy behavior forwarded frames to the frameHandler (if
				// present). Keep that behavior but convert the forwarded
				// bytes to parsed *Frame values.
				if s.frameHandler != nil {
					if frObj, ferr := fr.FrameFromRaw(frameBytes); ferr == nil && frObj != nil {
						frObj.FromExecute = false
						go s.frameHandler(frObj)
					}
					data = append(data[:start], data[start+total:]...)
					buffer.Reset()
					if len(data) > 0 {
						buffer.Write(data)
					}
					idleTimer.Reset(idleTimeout)
					continue
				}

				// No frameHandler set: return parsed frame(s) to caller.
				if frObj, ferr := fr.FrameFromRaw(frameBytes); ferr == nil && frObj != nil {
					frObj.FromExecute = false
					framesOut = append(framesOut, frObj)
				}
				data = append(data[:start], data[start+total:]...)
				buffer.Reset()
				if len(data) > 0 {
					buffer.Write(data)
				}
			}
			if len(framesOut) > 0 {
				return framesOut, nil
			}
			return nil, nil
		default:
		}
	}
}

func findFrame(data []byte) (start, total int, sender, msgType byte, ok bool) {
	for i := 0; i < len(data); i++ {
		if data[i] != 0xAA {
			continue
		}
		if i+4 >= len(data) {
			continue
		}
		payloadLen := int(data[i+2])
		tot := 5 + payloadLen + 2
		if i+tot > len(data) {
			continue
		}
		crcIdx := i + tot - 2
		crcVal := fr.CRC16(data[i:crcIdx])
		hi := byte((crcVal >> 8) & 0xFF)
		lo := byte(crcVal & 0xFF)
		if data[crcIdx] != hi && data[crcIdx+1] != lo && !(data[crcIdx] == lo && data[crcIdx+1] == hi) {
			continue
		}
		return i, tot, data[i+1], data[i+4], true
	}
	return 0, 0, 0, 0, false
}
