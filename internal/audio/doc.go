// Package audio holds the PCM utilities of the voice pipeline: framing into
// Opus packets, resampling, byte conversion, WAV files and level measurement.
//
// PCM is signed 16-bit. None of the stateful types is safe for concurrent use.
package audio
