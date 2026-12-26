package main

import (
	"errors"

	sherpa "github.com/k2-fsa/sherpa-onnx-go/v2/sherpa_onnx"
)

type sherpaEngine struct {
	extractor *sherpa.SpeakerEmbeddingExtractor
}

// openEngine loads the model. Each computation uses one thread, so that the
// number of concurrent ones is the number of cores used.
func openEngine(model string) (sherpaEngine, error) {
	e := sherpa.NewSpeakerEmbeddingExtractor(&sherpa.SpeakerEmbeddingExtractorConfig{Model: model, NumThreads: 1})
	if e == nil {
		return sherpaEngine{}, errors.New("voiceprint: the model cannot be loaded")
	}
	return sherpaEngine{e}, nil
}

func (e sherpaEngine) Dim() int { return e.extractor.Dim() }

func (e sherpaEngine) Embed(samples []float32) ([]float32, error) {
	s := e.extractor.CreateStream()
	defer sherpa.DeleteOnlineStream(s)
	s.AcceptWaveform(sampleRate, samples)
	s.InputFinished()
	if !e.extractor.IsReady(s) {
		return nil, errTooShort
	}
	return e.extractor.Compute(s), nil
}
