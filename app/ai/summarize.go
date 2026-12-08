// Recording summaries from a language model: a local Ollama server or any
// OpenAI-compatible chat completions endpoint (DeepSeek by default).
// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"e1ctl/internal/config"
)

// Summarizer turns a transcript into a short structured summary.
type Summarizer interface {
	// Name is the backend and model, stored next to the summary so the UI can
	// say what produced it.
	Name() string
	Summarize(ctx context.Context, title, transcript string) (string, error)
}

// promptSystem is the shared instruction. The transcript may be long and
// machine-recognised, so the prompt asks for a docile, faithful summary.
const promptSystem = `你是一名录音整理助手。用户会给你一段录音的语音识别转写文本，可能有错字、缺少标点或分段。
请用简体中文输出 Markdown 格式的总结：
1. 第一行：一句话概括这段录音的主要内容；
2. 「要点」小节：3-8 条要点，每条一句话；
3. 「待办 / 结论」小节（仅当原文有明确提到时才写）：决定、待办事项、时间、金额、人名等。
只依据转写文本，不要编造原文没有的信息；如果文本太短或无法理解，直接说明。`

// promptLimit is how much transcript is sent. A very long recording would
// otherwise crowd out the summary itself; the head and tail of a transcript
// carry the framing and the conclusions.
const promptLimit = 20000

// Prompt is the text sent to the model, exported for the HTTP tests.
func Prompt(title, transcript string) string {
	body := truncate(transcript, promptLimit)
	var b strings.Builder
	if title != "" {
		b.WriteString("录音标题：")
		b.WriteString(title)
		b.WriteString("\n\n")
	}
	b.WriteString("转写文本：\n")
	b.WriteString(body)
	return b.String()
}

// truncate keeps the head and the tail of s when it is longer than limit
// runes, marking the cut so the model knows text is missing.
func truncate(s string, limit int) string {
	runes := []rune(s)
	if len(runes) <= limit {
		return s
	}
	head := limit * 3 / 5
	tail := limit - head
	return string(runes[:head]) + "\n\n……（中间省略）……\n\n" + string(runes[len(runes)-tail:])
}

// OllamaSummarizer calls a local Ollama server's /api/chat.
type OllamaSummarizer struct {
	URL   string
	Model string
}

// Name implements Summarizer.
func (o OllamaSummarizer) Name() string { return "ollama/" + o.Model }

type ollamaChatResponse struct {
	Message struct {
		Content string `json:"content"`
	} `json:"message"`
	Error string `json:"error"`
}

// Summarize implements Summarizer.
func (o OllamaSummarizer) Summarize(ctx context.Context, title, transcript string) (string, error) {
	body, err := json.Marshal(map[string]any{
		"model":  o.Model,
		"stream": false,
		"options": map[string]any{
			"temperature": 0.2,
		},
		"messages": []map[string]string{
			{"role": "system", "content": promptSystem},
			{"role": "user", "content": Prompt(title, transcript)},
		},
	})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(o.URL, "/")+"/api/chat", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := doJSON(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var out ollamaChatResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&out); err != nil {
		return "", fmt.Errorf("解析 Ollama 响应失败：%w", err)
	}
	if out.Error != "" {
		return "", errors.New(out.Error)
	}
	if strings.TrimSpace(out.Message.Content) == "" {
		return "", errors.New("Ollama 返回了空总结，请确认模型 " + o.Model + " 已 pull")
	}
	return strings.TrimSpace(out.Message.Content), nil
}

// OpenAISummarizer calls an OpenAI-compatible /chat/completions endpoint.
// DeepSeek is the intended target; the same client works for any compatible
// server.
type OpenAISummarizer struct {
	URL    string
	Model  string
	APIKey string
}

// Name implements Summarizer.
func (o OpenAISummarizer) Name() string { return o.Model }

type openAIChatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

// Summarize implements Summarizer.
func (o OpenAISummarizer) Summarize(ctx context.Context, title, transcript string) (string, error) {
	body, err := json.Marshal(map[string]any{
		"model":       o.Model,
		"temperature": 0.2,
		"stream":      false,
		"messages": []map[string]string{
			{"role": "system", "content": promptSystem},
			{"role": "user", "content": Prompt(title, transcript)},
		},
	})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(o.URL, "/")+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+o.APIKey)
	resp, err := doJSON(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var out openAIChatResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&out); err != nil {
		return "", fmt.Errorf("解析总结服务响应失败：%w", err)
	}
	if out.Error != nil && out.Error.Message != "" {
		return "", errors.New(out.Error.Message)
	}
	if len(out.Choices) == 0 || strings.TrimSpace(out.Choices[0].Message.Content) == "" {
		return "", errors.New("总结服务返回了空结果")
	}
	return strings.TrimSpace(out.Choices[0].Message.Content), nil
}

// doJSON sends req and turns a non-2xx reply into an error that quotes the
// explanation the server sent, which is usually the useful part.
func doJSON(req *http.Request) (*http.Response, error) {
	resp, err := (&http.Client{}).Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return resp, nil
	}
	defer resp.Body.Close()
	msg, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<10))
	detail := strings.TrimSpace(string(msg))
	if detail == "" {
		detail = resp.Status
	}
	return nil, fmt.Errorf("总结服务返回 HTTP %d：%s", resp.StatusCode, detail)
}

// OllamaReachable reports whether an Ollama server answers at url. It is a
// short probe: the answer only decides which backend to try first.
func OllamaReachable(ctx context.Context, url string) bool {
	probe, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(probe, http.MethodGet, strings.TrimRight(url, "/")+"/api/tags", nil)
	if err != nil {
		return false
	}
	resp, err := (&http.Client{}).Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	return resp.StatusCode == http.StatusOK
}

// ErrSummaryOff is returned when summarisation is switched off in the config.
var ErrSummaryOff = errors.New("总结功能已关闭（ai.summary_backend: off）")

// NewSummarizer picks the backend from the configuration. With auto it prefers
// a reachable local Ollama and falls back to DeepSeek when a key is set, so a
// machine with both uses the private one.
func NewSummarizer(ctx context.Context, cfg config.AI) (Summarizer, error) {
	ollama := OllamaSummarizer{URL: cfg.OllamaURL, Model: cfg.OllamaModel}
	deepseek := OpenAISummarizer{URL: cfg.DeepSeekURL, Model: cfg.DeepSeekModel, APIKey: cfg.DeepSeekKey}

	switch cfg.SummaryBackend {
	case "off":
		return nil, ErrSummaryOff
	case "ollama":
		if !OllamaReachable(ctx, cfg.OllamaURL) {
			return nil, fmt.Errorf("连接不到本地 Ollama（%s），请确认它正在运行", cfg.OllamaURL)
		}
		return ollama, nil
	case "deepseek":
		if deepseek.APIKey == "" {
			return nil, errors.New("未配置 DeepSeek API key，请设置环境变量 E1CTL_DEEPSEEK_API_KEY")
		}
		return deepseek, nil
	default: // auto
		if OllamaReachable(ctx, cfg.OllamaURL) {
			return ollama, nil
		}
		if deepseek.APIKey != "" {
			return deepseek, nil
		}
		return nil, fmt.Errorf("没有可用的总结后端：本地 Ollama（%s）未运行，且未配置 DeepSeek API key", cfg.OllamaURL)
	}
}
