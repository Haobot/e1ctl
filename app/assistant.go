// The AI bindings: model download, transcription and summarisation, plus the
// rename action that shares the library dialog.
// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"e1ctl/app/ai"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// aiEvent is the payload of the "ai" Wails event. It carries progress for the
// model download and the transcription, and the terminal state of a job.
type aiEvent struct {
	// Kind is models, transcribe, summary, done or failed.
	Kind string `json:"kind"`
	// Stage is a finer step inside the kind (downloading, decoding, …).
	Stage string `json:"stage,omitempty"`
	// ID is the recording the event belongs to, when there is one.
	ID string `json:"id,omitempty"`
	// Done and Total are download bytes; Total is 0 when unknown.
	Done  int64 `json:"done,omitempty"`
	Total int64 `json:"total,omitempty"`
	// AtSec is the transcription position in seconds.
	AtSec float64 `json:"atSec,omitempty"`
	// Chars is the length of the produced text.
	Chars int `json:"chars,omitempty"`
	// Error is set on a failed job.
	Error string `json:"error,omitempty"`
}

// emit sends one ai event to the frontend.
func (a *App) emit(ev aiEvent) {
	if a.ctx == nil {
		return
	}
	runtime.EventsEmit(a.ctx, "ai", ev)
}

// AIStatus describes the AI features for the frontend: what is installed and
// which summary backend would be used.
type AIStatus struct {
	ModelDir      string `json:"modelDir"`
	ModelsReady   bool   `json:"modelsReady"`
	MissingModels int    `json:"missingModels"`
	Language      string `json:"language"`
	// Backend is the configured summary backend (auto, ollama, deepseek, off).
	Backend string `json:"backend"`
	// BackendName is the model that would actually answer, when it is known.
	BackendName   string `json:"backendName"`
	OllamaReady   bool   `json:"ollamaReady"`
	DeepSeekReady bool   `json:"deepSeekReady"`
}

// AIStatus reports the state of the AI features.
func (a *App) AIStatus() (AIStatus, error) {
	e, err := a.engine()
	if err != nil {
		return AIStatus{}, err
	}
	models := ai.ModelPaths(e.cfg.AI.ModelDir)
	st := AIStatus{
		ModelDir:      models.Dir,
		ModelsReady:   models.Ready(),
		MissingModels: len(models.Missing()),
		Language:      e.cfg.AI.Language,
		Backend:       e.cfg.AI.SummaryBackend,
		DeepSeekReady: e.cfg.AI.DeepSeekKey != "",
	}
	switch e.cfg.AI.SummaryBackend {
	case "ollama":
		st.OllamaReady = ai.OllamaReachable(a.ctx, e.cfg.AI.OllamaURL)
		if st.OllamaReady {
			st.BackendName = "ollama/" + e.cfg.AI.OllamaModel
		}
	case "deepseek":
		if st.DeepSeekReady {
			st.BackendName = e.cfg.AI.DeepSeekModel
		}
	default: // auto
		st.OllamaReady = ai.OllamaReachable(a.ctx, e.cfg.AI.OllamaURL)
		switch {
		case st.OllamaReady:
			st.BackendName = "ollama/" + e.cfg.AI.OllamaModel
		case st.DeepSeekReady:
			st.BackendName = e.cfg.AI.DeepSeekModel
		}
	}
	return st, nil
}

// DownloadModels fetches whichever speech models are missing. It blocks until
// the download is done and reports progress through "ai" events.
func (a *App) DownloadModels() error {
	e, err := a.engine()
	if err != nil {
		return err
	}
	if !a.aiJob.TryLock() {
		return errors.New("已有 AI 任务在进行中，请稍候")
	}
	defer a.aiJob.Unlock()
	models := ai.ModelPaths(e.cfg.AI.ModelDir)
	if models.Ready() {
		return nil
	}
	a.emit(aiEvent{Kind: "models", Stage: "downloading"})
	err = ai.EnsureModels(a.ctx, e.cfg.AI.ModelDir, e.cfg.AI.ModelMirror, func(stage string, done, total int64) {
		a.emit(aiEvent{Kind: "models", Stage: stage, Done: done, Total: total})
	})
	if err != nil {
		a.emit(aiEvent{Kind: "failed", Stage: "models", Error: err.Error()})
		return err
	}
	a.emit(aiEvent{Kind: "done", Stage: "models"})
	return nil
}

// TranscribeRecording runs offline speech-to-text over a downloaded recording,
// stores the transcript and returns it. It blocks for as long as the
// recognition takes and reports progress through "ai" events.
func (a *App) TranscribeRecording(id string) (string, error) {
	e, err := a.engine()
	if err != nil {
		return "", err
	}
	rec, ok, err := e.a.Store.Recording(a.ctx, id)
	if err != nil {
		return "", err
	}
	if !ok || rec.LocalPath == "" {
		return "", errors.New("请先把这条录音下载到本机，再转写")
	}
	if !a.aiJob.TryLock() {
		return "", errors.New("已有 AI 任务在进行中，请稍候")
	}
	defer a.aiJob.Unlock()

	models := ai.ModelPaths(e.cfg.AI.ModelDir)
	if !models.Ready() {
		a.emit(aiEvent{Kind: "models", Stage: "downloading", ID: id})
		if err := ai.EnsureModels(a.ctx, e.cfg.AI.ModelDir, e.cfg.AI.ModelMirror, func(stage string, done, total int64) {
			a.emit(aiEvent{Kind: "models", Stage: stage, ID: id, Done: done, Total: total})
		}); err != nil {
			a.emit(aiEvent{Kind: "failed", Stage: "models", ID: id, Error: err.Error()})
			return "", err
		}
	}

	a.emit(aiEvent{Kind: "transcribe", Stage: "loading", ID: id})
	tr := ai.NewTranscriber(models, e.cfg.AI.Language)
	res, err := tr.Transcribe(a.ctx, rec.LocalPath, func(at time.Duration) {
		a.emit(aiEvent{Kind: "transcribe", Stage: "decoding", ID: id, AtSec: at.Seconds()})
	})
	if err != nil {
		a.emit(aiEvent{Kind: "failed", Stage: "transcribe", ID: id, Error: err.Error()})
		return "", err
	}
	if strings.TrimSpace(res.Text) == "" {
		err := errors.New("没有识别到语音内容")
		a.emit(aiEvent{Kind: "failed", Stage: "transcribe", ID: id, Error: err.Error()})
		return "", err
	}
	if err := e.a.Store.SetTranscript(a.ctx, id, res.Text, res.Language); err != nil {
		a.emit(aiEvent{Kind: "failed", Stage: "transcribe", ID: id, Error: err.Error()})
		return "", err
	}
	a.emit(aiEvent{Kind: "done", Stage: "transcribe", ID: id, Chars: len([]rune(res.Text))})
	return res.Text, nil
}

// SummarizeRecording builds a summary from the stored transcript. The
// transcript has to exist first: the model is told to summarise the recording,
// not the audio it never hears.
func (a *App) SummarizeRecording(id string) (string, error) {
	e, err := a.engine()
	if err != nil {
		return "", err
	}
	rec, ok, err := e.a.Store.Recording(a.ctx, id)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", errors.New("找不到这条录音")
	}
	note, ok, err := e.a.Store.AINote(a.ctx, id)
	if err != nil {
		return "", err
	}
	if !ok || strings.TrimSpace(note.Transcript) == "" {
		return "", errors.New("请先转写这条录音，再生成总结")
	}
	if !a.aiJob.TryLock() {
		return "", errors.New("已有 AI 任务在进行中，请稍候")
	}
	defer a.aiJob.Unlock()

	ctx := a.ctx
	timeout := e.cfg.AI.Timeout.Duration()
	if timeout <= 0 {
		timeout = 5 * time.Minute
	}
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	title := rec.Title
	if title == "" {
		title = rec.ID
	}
	sum, err := ai.NewSummarizer(reqCtx, e.cfg.AI)
	if err != nil {
		a.emit(aiEvent{Kind: "failed", Stage: "summary", ID: id, Error: err.Error()})
		return "", err
	}
	a.emit(aiEvent{Kind: "summary", Stage: "asking", ID: id})
	text, err := sum.Summarize(reqCtx, title, note.Transcript)
	if err != nil {
		a.emit(aiEvent{Kind: "failed", Stage: "summary", ID: id, Error: err.Error()})
		return "", err
	}
	if err := e.a.Store.SetSummary(a.ctx, id, text, sum.Name()); err != nil {
		a.emit(aiEvent{Kind: "failed", Stage: "summary", ID: id, Error: err.Error()})
		return "", err
	}
	a.emit(aiEvent{Kind: "done", Stage: "summary", ID: id, Chars: len([]rune(text))})
	return text, nil
}

// NoteView is the AI text of one recording, shaped for the frontend.
type NoteView struct {
	ID             string    `json:"id"`
	Transcript     string    `json:"transcript"`
	TranscriptLang string    `json:"transcriptLang"`
	TranscriptAt   time.Time `json:"transcriptAt"`
	Summary        string    `json:"summary"`
	SummaryModel   string    `json:"summaryModel"`
	SummaryAt      time.Time `json:"summaryAt"`
}

// RecordingNote returns the transcript and summary of one recording.
func (a *App) RecordingNote(id string) (NoteView, error) {
	e, err := a.engine()
	if err != nil {
		return NoteView{}, err
	}
	note, _, err := e.a.Store.AINote(a.ctx, id)
	if err != nil {
		return NoteView{}, err
	}
	return NoteView{
		ID:             id,
		Transcript:     note.Transcript,
		TranscriptLang: note.TranscriptLang,
		TranscriptAt:   note.TranscriptAt,
		Summary:        note.Summary,
		SummaryModel:   note.SummaryModel,
		SummaryAt:      note.SummaryAt,
	}, nil
}

// SetRecordingTitle renames a recording in the library. The pen's own title is
// untouched: this is the local name the list shows.
func (a *App) SetRecordingTitle(id, title string) error {
	e, err := a.engine()
	if err != nil {
		return err
	}
	title = strings.TrimSpace(title)
	if title == "" {
		return errors.New("标题不能为空")
	}
	if n := len([]rune(title)); n > 120 {
		return fmt.Errorf("标题最长 120 个字，当前 %d 个", n)
	}
	ok, err := e.a.Store.RenameRecording(a.ctx, id, title)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("这条录音还没有下载到本机，无法重命名")
	}
	return nil
}
